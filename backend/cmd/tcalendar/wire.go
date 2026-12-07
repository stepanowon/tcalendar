package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	memberhttp "tcalendar/backend/internal/member/adapter/http"
	memberjobs "tcalendar/backend/internal/member/adapter/jobs"
	memberpg "tcalendar/backend/internal/member/adapter/postgres"
	memberapi "tcalendar/backend/internal/member/api"
	memberapp "tcalendar/backend/internal/member/app"
	"tcalendar/backend/internal/platform/auth"
	"tcalendar/backend/internal/platform/clock"
	"tcalendar/backend/internal/platform/config"
	"tcalendar/backend/internal/platform/db"
	"tcalendar/backend/internal/platform/events"
	"tcalendar/backend/internal/platform/httpx"
	"tcalendar/backend/internal/platform/jobs"
	"tcalendar/backend/internal/platform/mail"
	schedulehttp "tcalendar/backend/internal/schedule/adapter/http"
	schedulemember "tcalendar/backend/internal/schedule/adapter/member"
	schedulepg "tcalendar/backend/internal/schedule/adapter/postgres"
	scheduleapi "tcalendar/backend/internal/schedule/api"
	scheduleapp "tcalendar/backend/internal/schedule/app"
	sharinghttp "tcalendar/backend/internal/sharing/adapter/http"
	sharingjobs "tcalendar/backend/internal/sharing/adapter/jobs"
	sharingmember "tcalendar/backend/internal/sharing/adapter/member"
	sharingpg "tcalendar/backend/internal/sharing/adapter/postgres"
	sharingschedule "tcalendar/backend/internal/sharing/adapter/schedule"
	sharingapp "tcalendar/backend/internal/sharing/app"
)

// App은 조립 루트가 묶은 의존이다. 포트 구현 연결, 이벤트 구독 순서,
// 제약 매핑 등록, 라우트·작업 등록은 이후 Task에서 이곳에 추가한다(PR-05).
type App struct {
	Config config.Config
	Clock  clock.Clock
	Logger *slog.Logger
}

// newApp은 설정·시계·로거를 묶어 App을 만든다.
func newApp(cfg config.Config, clk clock.Clock, logger *slog.Logger) *App {
	return &App{Config: cfg, Clock: clk, Logger: logger}
}

// newErrorMapper는 컨텍스트별 제약 이름 → 도메인 오류 표를 모두 등록한 매퍼를 만든다(CODE-06, Q-239).
// 컨텍스트를 추가하면 여기에 그 표를 등록한다. 등록 실패(빈 이름, 중복)는 조립 오류다.
func newErrorMapper() (*db.ErrorMapper, error) {
	mapper := db.NewErrorMapper()
	tables := []struct {
		name  string
		table map[string]error
	}{
		{"member", memberpg.ConstraintErrors()},
		{"schedule", schedulepg.ConstraintErrors()},
		{"sharing", sharingpg.ConstraintErrors()},
	}
	for _, t := range tables {
		for constraint, domainErr := range t.table {
			if err := mapper.Register(constraint, domainErr); err != nil {
				return nil, fmt.Errorf("register %s constraint errors: %w", t.name, err)
			}
		}
	}
	return mapper, nil
}

// registerSubscribers는 이벤트 구독을 등록 순서대로 연결한다(ADR-08, 아키텍처 5.4·5.5절).
// 같은 이벤트의 구독자는 등록한 순서대로 실행되므로 순서가 곧 규칙이다.
//
// MemberWithdrawn: 공유를 먼저 처리해야 종료 사유가 범위 소멸이 아닌 회원 탈퇴로 남는다(아키텍처 5.5절).
// 공유 구독(관계 철회, 대기 요청 취소)은 일정 구독보다 앞에 등록한다(BE-40). 회원 정리(3단계)는 BE-20이 맨 뒤에 둔다.
func registerSubscribers(d *events.Dispatcher, cs *scheduleapp.CategorySubscribers, tz *scheduleapp.TimeZoneSubscribers, sh *sharingapp.Cascade) {
	events.Subscribe(d, "schedule.category.on_member_activated", cs.OnMemberActivated)
	// 공유 연쇄(BE-40): 대기 요청 취소·보낸 메시지 삭제·관계 MEMBER_WITHDRAWN 철회를 일정 구독보다 먼저 한다.
	events.Subscribe(d, "sharing.on_member_withdrawn", sh.OnMemberWithdrawn)
	events.Subscribe(d, "schedule.category.on_member_withdrawn", cs.OnMemberWithdrawn)
	// CategoryDeleted: 범위에서 빼고 빈 관계는 SCOPE_EMPTIED로 철회한다(BR-16, BR-47). 같은 이벤트의 다른 구독자는 없다.
	events.Subscribe(d, "sharing.on_category_deleted", sh.OnCategoryDeleted)
	// MemberTimeZoneChanged: 시각 반복 일정의 기준 시간대와 파생 값을 같은 트랜잭션에서 다시 계산한다(BR-06, Q-138).
	events.Subscribe(d, "schedule.on_member_time_zone_changed", tz.OnMemberTimeZoneChanged)
}

// server는 조립을 마친 HTTP 서버와 정리 함수다.
type server struct {
	http  *nethttp.Server
	jobs  *jobs.Client
	close func()
}

// secretsAdapter는 platform/auth의 비밀 값 함수를 app 포트(AuthSecrets, SecretHasher)로 잇는다.
type secretsAdapter struct{}

func (secretsAdapter) New() (string, error) { return auth.NewSecret(nil) }
func (secretsAdapter) Hash(secret string) []byte {
	return auth.HashSecret(secret)
}

// mailQueueAdapter는 메일 작업을 호출자의 트랜잭션에 등록한다(ADR-07).
// MailKind → 작업 메일 종류 문자열 표는 memberjobs.MailTypeFor가 정한다(BE-12).
type mailQueueAdapter struct{ jobs *jobs.Client }

func (a mailQueueAdapter) EnqueueMail(ctx context.Context, kind memberapp.MailKind, recordID uuid.UUID, to string) error {
	mailType, err := memberjobs.MailTypeFor(kind)
	if err != nil {
		return err
	}
	return a.jobs.EnqueueTx(ctx, jobs.MailArgs{MailType: mailType, RecordID: recordID, To: to})
}

// newSharingWorkers는 공유 요청 만료 주기 작업(5분, BR-35, Q-185)을 워커 모음에 등록하고 주기 작업 구성을 돌려준다(BE-38).
func newSharingWorkers(clk clock.Clock, logger *slog.Logger, txm *db.TxManager, workers *river.Workers) ([]jobs.PeriodicJob, error) {
	expirer := sharingapp.NewRequestExpirer(sharingapp.RequestExpirerDeps{
		Tx: txm, Requests: sharingpg.NewRequestRepository(txm), Clock: clk,
	})
	if err := sharingjobs.Register(workers, expirer, logger); err != nil {
		return nil, fmt.Errorf("sharing workers: %w", err)
	}
	return sharingjobs.PeriodicJobs(), nil
}

// newMemberWorkers는 member 메일 워커와 주기 정리 워커를 등록한 River 워커 모음과 주기 작업 구성을 만든다(ADR-04, ADR-07).
func newMemberWorkers(cfg config.Config, clk clock.Clock, logger *slog.Logger, txm *db.TxManager, repos *memberpg.Repositories) (*river.Workers, []jobs.PeriodicJob, error) {
	sender, err := mail.NewSender(mail.Config{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		TLS: mail.TLSMode(cfg.SMTPTLS), From: cfg.SMTPFrom,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("mail sender: %w", err)
	}
	templates, err := memberjobs.ParseTemplates()
	if err != nil {
		return nil, nil, err
	}
	mailJobs := memberapp.NewMailJobs(memberapp.MailJobsDeps{
		Tx: txm, Links: repos.Links, Secrets: secretsAdapter{}, Generator: secretsAdapter{}, Clock: clk,
		Members: repos.Members, MailRecords: repos.MailRecords, LoginFailures: repos.LoginFailures,
		RecheckFailures: repos.RecheckFailures, Sessions: repos.Sessions,
	})
	workers := river.NewWorkers()
	err = memberjobs.Register(workers, memberjobs.Deps{
		Mail: memberjobs.MailWorkerDeps{
			Links: mailJobs, Sender: sender, Templates: templates,
			Origin: cfg.PublicOrigin, Clock: clk, Logger: logger,
		},
		Purger: mailJobs,
	})
	if err != nil {
		return nil, nil, err
	}
	return workers, memberjobs.PeriodicJobs(), nil
}

// memberEventsAdapter는 app의 이벤트 포트를 member/api 이벤트 발행으로 바꾼다(ADR-08).
type memberEventsAdapter struct{ d *events.Dispatcher }

// MemberWithdrawn은 회원 탈퇴를 같은 트랜잭션의 구독자에게 동기 발행한다(ADR-08, BE-20).
func (a memberEventsAdapter) MemberWithdrawn(ctx context.Context, id uuid.UUID, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberWithdrawn{MemberID: id, At: at})
}

func (a memberEventsAdapter) MemberTimeZoneChanged(ctx context.Context, id uuid.UUID, oldTZ, newTZ string, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberTimeZoneChanged{MemberID: id, Old: oldTZ, New: newTZ, At: at})
}

func (a memberEventsAdapter) MemberActivated(ctx context.Context, id uuid.UUID, at time.Time) error {
	return a.d.Publish(ctx, memberapi.MemberActivated{MemberID: id, At: at})
}

// categoryEventsAdapter는 schedule/app의 카테고리 이벤트 포트를 schedule/api 이벤트 발행으로 바꾼다(ADR-08).
type categoryEventsAdapter struct{ d *events.Dispatcher }

func (a categoryEventsAdapter) CategoryDeleted(ctx context.Context, categoryID, ownerID uuid.UUID, at time.Time) error {
	return a.d.Publish(ctx, scheduleapi.CategoryDeleted{CategoryID: categoryID, OwnerID: ownerID, At: at})
}

// newServer는 serve 모드의 의존을 조립한다. 순서: DB 풀 → 트랜잭션·오류 매퍼 → 이벤트 구독 → 작업 클라이언트 →
// 인증(토큰, 회원 상태 확인) → HTTP 서버 → 컨텍스트별 라우트. 실패하면 이미 연 풀을 닫는다.
func newServer(ctx context.Context, a *App) (*server, error) {
	cfg := a.Config
	if err := cfg.ValidateServe(); err != nil {
		return nil, err
	}
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			pool.Close()
		}
	}()
	clk := a.Clock

	mapper, err := newErrorMapper()
	if err != nil {
		return nil, err
	}
	txm := db.NewTxManager(pool, mapper)

	// 이벤트: 발행자의 트랜잭션에서 등록 순서대로 동기 실행한다.
	dispatcher := events.NewDispatcher()
	categories := schedulepg.NewCategoryRepository(txm)
	schedules := schedulepg.NewOwnerScheduleRepository(txm)
	scheduleRepo := schedulepg.NewScheduleRepository(txm)
	completions := schedulepg.NewCompletionRepository(txm)
	sharingRequests := sharingpg.NewRequestRepository(txm)
	sharingShares := sharingpg.NewShareRepository(txm)
	sharerCategories := sharingschedule.NewCategories(schedulepg.NewCategoryFacade(categories))
	registerSubscribers(dispatcher,
		scheduleapp.NewCategorySubscribers(categories, schedules, clk),
		scheduleapp.NewTimeZoneSubscribers(scheduleRepo, completions, clk),
		sharingapp.NewCascade(sharingapp.CascadeDeps{Shares: sharingShares, Requests: sharingRequests, Categories: sharerCategories}))

	// 인증: 서명 키(현재, 선택적 이전)와 매 요청 회원 상태 확인.
	key := auth.Key{ID: cfg.JWTKeyID, Secret: []byte(cfg.JWTSecret)}
	var prev *auth.Key
	if cfg.JWTPreviousKeyID != "" {
		prev = &auth.Key{ID: cfg.JWTPreviousKeyID, Secret: []byte(cfg.JWTPreviousSecret)}
	}
	tokens, err := auth.NewTokens(clk, key, prev)
	if err != nil {
		return nil, fmt.Errorf("tokens: %w", err)
	}
	repos := memberpg.NewRepositories(txm)

	// 작업 큐: 메일 발송 워커와 회원 주기 정리 작업을 등록한다. Start·Stop은 serve가 한다.
	workers, periodic, err := newMemberWorkers(cfg, clk, a.Logger, txm, repos)
	if err != nil {
		return nil, err
	}
	sharingPeriodic, err := newSharingWorkers(clk, a.Logger, txm, workers)
	if err != nil {
		return nil, err
	}
	periodic = append(periodic, sharingPeriodic...)
	jobClient, err := jobs.NewClient(pool, workers, periodic, a.Logger)
	if err != nil {
		return nil, fmt.Errorf("jobs client: %w", err)
	}

	isActive := memberapi.NewMemberActive(txm, repos.Members)
	authenticator := auth.NewAuthenticator(tokens, auth.MemberActiveFunc(isActive))

	srv, err := httpx.NewServer(httpx.Options{
		Logger: a.Logger, Clock: clk, PublicOrigin: cfg.PublicOrigin, TrustedProxies: cfg.SplitTrustedProxies(),
		Authenticator: authenticator,
		MemberLimiter: httpx.NewRateLimiter(clk, httpx.MemberLimitCapacity, httpx.MemberLimitRefill),
	})
	if err != nil {
		return nil, fmt.Errorf("http server: %w", err)
	}

	// 비인증 엔드포인트(EP-01, EP-02, EP-10~EP-16)가 IP 제한기 하나를 공유한다(Q-132).
	ipLimiter := httpx.NewRateLimiter(clk, httpx.IPLimitCapacity, httpx.IPLimitRefill)
	hasher := auth.NewHasher(nil, 0)

	signup := memberapp.NewSignup(memberapp.SignupDeps{
		Tx: txm, Members: repos.Members, Links: repos.Links, MailRecords: repos.MailRecords,
		Hasher: hasher, Secrets: secretsAdapter{}, Mail: mailQueueAdapter{jobs: jobClient},
		Events: memberEventsAdapter{d: dispatcher}, Clock: clk,
	})
	memberhttp.NewSignupHandler(signup, ipLimiter).Register(srv.Public)

	authn := memberapp.NewAuth(memberapp.AuthDeps{
		Tx: txm, Members: repos.Members, LoginFailures: repos.LoginFailures, Sessions: repos.Sessions,
		Hasher: hasher, Tokens: tokens, Secrets: secretsAdapter{}, Clock: clk,
	})
	memberhttp.NewAuthHandler(authn, ipLimiter).Register(srv.Public)

	// 가입 인증 메일 다시 보내기(BE-14): 로그인 실패 계수를 Auth와 공유한다(Q-208).
	resend := memberapp.NewResend(memberapp.ResendDeps{
		Tx: txm, Members: repos.Members, Links: repos.Links, MailRecords: repos.MailRecords,
		LoginFailures: repos.LoginFailures, Hasher: hasher, Mail: mailQueueAdapter{jobs: jobClient}, Clock: clk,
	})
	memberhttp.NewResendHandler(resend, ipLimiter).Register(srv.Public)

	// 비밀번호 재설정(BE-15): 요청·링크 확인·완료가 공개 IP 제한기를 공유한다(Q-132).
	reset := memberapp.NewPasswordReset(memberapp.ResetDeps{
		Tx: txm, Members: repos.Members, Links: repos.Links, MailRecords: repos.MailRecords,
		Sessions: repos.Sessions, LoginFailures: repos.LoginFailures, RecheckFailures: repos.RecheckFailures,
		Hasher: hasher, Secrets: secretsAdapter{}, Mail: mailQueueAdapter{jobs: jobClient}, Clock: clk,
	})
	memberhttp.NewResetHandler(reset, ipLimiter).Register(srv.Public)

	// 내 정보·시간대·비밀번호 변경(BE-16). 현재 비밀번호 재확인은 EP-22~EP-24가 한 인스턴스를 공유한다(Q-223).
	recheck := memberapp.NewRecheck(memberapp.RecheckDeps{Failures: repos.RecheckFailures, Verifier: hasher, Clock: clk})
	profile := memberapp.NewProfile(memberapp.ProfileDeps{
		Tx: txm, Members: repos.Members, Sessions: repos.Sessions, Rotator: repos.Sessions, Recheck: recheck,
		Hasher: hasher, Tokens: tokens, Secrets: secretsAdapter{}, Events: memberEventsAdapter{d: dispatcher}, Clock: clk,
	})
	memberhttp.NewProfileHandler(profile).Register(srv.Protected)

	// 회원 탈퇴(BE-20). 재확인은 recheck를 공유하고(Q-223), MemberWithdrawn 구독 순서는 registerSubscribers가 정한다.
	withdrawal := memberapp.NewWithdrawal(memberapp.WithdrawalDeps{
		Tx: txm, Members: repos.Members, Sessions: repos.Sessions, Links: repos.Links, LinkIDs: repos.Links,
		MailRecords: repos.MailRecords, LoginFailures: repos.LoginFailures, RecheckFailures: repos.RecheckFailures,
		MailJobs: repos.MailJobs, Recheck: recheck, Events: memberEventsAdapter{d: dispatcher}, Clock: clk,
	})
	memberhttp.NewWithdrawHandler(withdrawal).Register(srv.Protected)

	// 이메일 변경 요청·인증(BE-17). 재확인은 위 recheck를 공유한다(Q-223). 인증(EP-13)은 공개 IP 제한기를 쓴다.
	emailChange := memberapp.NewEmailChange(memberapp.EmailChangeDeps{
		Tx: txm, Members: repos.Members, Links: repos.Links, MailRecords: repos.MailRecords,
		Secrets: secretsAdapter{}, Mail: mailQueueAdapter{jobs: jobClient}, Recheck: recheck, Clock: clk,
	})
	emailChangeHandler := memberhttp.NewEmailChangeHandler(emailChange, ipLimiter)
	emailChangeHandler.RegisterPublic(srv.Public)
	emailChangeHandler.RegisterProtected(srv.Protected)

	// 회원 조회 파사드: 일정·공유 컨텍스트가 member/api로만 회원을 읽는다(DEP-03).
	memberFacade := memberapi.NewFacade(repos.Members)

	// 카테고리(BE-19). 삭제 영향의 공유 부분(EP-33, Q-92)은 공유 컨텍스트가 계산한다(BE-40).
	categoryService := scheduleapp.NewCategories(scheduleapp.CategoriesDeps{
		Tx: txm, Categories: categories, Events: categoryEventsAdapter{d: dispatcher}, Clock: clk,
		Shares: sharingschedule.NewCategoryImpacts(sharingapp.NewCategoryImpact(sharingapp.CategoryImpactDeps{
			Shares: sharingShares, Members: sharingmember.NewMembers(memberFacade, memberFacade),
			Categories: sharerCategories, LoginIDs: sharingmember.NewLoginIDs(memberFacade),
		})),
	})
	schedulehttp.NewCategoryHandler(categoryService).Register(srv.Protected)

	// 일정 등록·등록 검증 전용(BE-26). 소유자 시간대는 member/api 파사드를 schedule/adapter/member가 감싼다(DEP-03).
	scheduleService := scheduleapp.NewSchedules(scheduleapp.SchedulesDeps{
		Tx: txm, Schedules: scheduleRepo, Completions: completions, Categories: categories,
		Owners: schedulemember.NewOwnerProfiles(memberFacade), Clock: clk,
		// 목록 커서 서명 키는 JWT 서명 비밀에서 용도 라벨로 파생한다(Q-205, Q-304).
		CursorKey: scheduleapp.DeriveCursorKey(a.Config.JWTSecret),
		// 공유받은 일정(BE-39): 보는 회원의 ACTIVE 범위와 공유자 이름을 요청마다 읽는다(Q-90, DEP-03).
		ShareScopes: sharingschedule.NewShareScopes(sharingShares, sharingmember.NewMembers(memberFacade, memberFacade)),
	})
	schedulehttp.NewScheduleHandler(scheduleService).Register(srv.Protected)

	// 공유 대상 찾기·요청·보낸 요청·취소(BE-35). EP-60·EP-61이 회원 버킷 하나를 공유한다(Q-224).
	requestService := sharingapp.NewRequests(sharingapp.RequestsDeps{
		Tx: txm, Requests: sharingRequests,
		Members: sharingmember.NewMembers(memberFacade, memberFacade),
		Zones:   sharingmember.NewTimeZones(memberFacade),
		Clock:   clk,
		// 보낸 요청 커서 서명 키(Q-304).
		CursorKey: sharingapp.DeriveCursorKey(a.Config.JWTSecret),
	})
	shareTargetLimiter := httpx.NewRateLimiter(clk, httpx.ShareTargetLimitCapacity, httpx.ShareTargetLimitRefill)
	sharinghttp.NewRequestHandler(requestService, shareTargetLimiter).Register(srv.Protected)

	// 공유 관계 조회·공유 취소·공유 해제(BE-37). 공유 중 관계의 요청자에게만 로그인 식별자를 보인다(Q-89).
	shareService := sharingapp.NewShares(sharingapp.SharesDeps{
		Tx: txm, Shares: sharingShares,
		Members:    sharingmember.NewMembers(memberFacade, memberFacade),
		Categories: sharerCategories,
		Zones:      sharingmember.NewTimeZones(memberFacade),
		LoginIDs:   sharingmember.NewLoginIDs(memberFacade),
		Clock:      clk,
	})
	sharinghttp.NewShareHandler(shareService).Register(srv.Protected)

	// 받은 요청 목록·건수·승인·거절(BE-36). 잠금 순서는 데이터 모델 9.1·9.2절을 따른다.
	receivedService := sharingapp.NewReceived(sharingapp.ReceivedDeps{
		Tx: txm, Requests: sharingRequests, Shares: sharingShares,
		Members:    sharingmember.NewMembers(memberFacade, memberFacade),
		Categories: sharerCategories,
		Zones:      sharingmember.NewTimeZones(memberFacade),
		LoginIDs:   sharingmember.NewLoginIDs(memberFacade),
		Clock:      clk,
		CursorKey:  sharingapp.DeriveCursorKey(a.Config.JWTSecret),
	})
	sharinghttp.NewReceivedHandler(receivedService).Register(srv.Protected)

	ok = true
	return &server{
		close: pool.Close,
		jobs:  jobClient,
		http: &nethttp.Server{
			Addr: cfg.HTTPAddr, Handler: srv.Handler,
			ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
			WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
		},
	}, nil
}

// shutdownTimeout은 진행 중인 요청을 기다리는 최대 시간이다.
const shutdownTimeout = 15 * time.Second

// run은 ctx가 끝나거나 수신이 실패할 때까지 HTTP를 연다. 끝나면 요청을 마무리하고 풀을 닫는다.
func (s *server) run(ctx context.Context, logger *slog.Logger) error {
	defer s.close()
	if err := s.jobs.Start(ctx); err != nil {
		return fmt.Errorf("start jobs: %w", err)
	}
	// 작업은 HTTP를 닫은 뒤 마무리한다. 진행 중인 작업이 끝나기를 기다린다.
	defer func() {
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if err := s.jobs.Stop(sctx); err != nil {
			logger.Error("stop jobs failed")
		}
	}()
	errc := make(chan error, 1)
	go func() { errc <- s.http.ListenAndServe() }()
	logger.Info("listening")
	select {
	case err := <-errc:
		if err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			return fmt.Errorf("listen: %w", err)
		}
		return nil
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if err := s.http.Shutdown(sctx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}
