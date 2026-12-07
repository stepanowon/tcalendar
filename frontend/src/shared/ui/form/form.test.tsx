// FE-05 완료 조건 3: 오류 2건 이상인 폼에 요약과 필드별 안내가 함께 보이고 입력값이 유지된다 (NFR-51, 와이어프레임 6.5절)
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { messageForFieldError } from '@/shared/messages';
import { Button } from './Button';
import { ErrorSummary, type ErrorSummaryItem } from './ErrorSummary';
import { FieldError, fieldErrorId } from './FieldError';
import { TextField } from './TextField';

const LABELS: Record<string, string> = { title: '제목', start: '시작', end: '종료' };

// 시험용 작은 폼: 제목·시작 필수, 종료는 시작보다 앞설 수 없음
function TestForm({ onSubmitted }: { onSubmitted?: () => void }) {
  const [values, setValues] = useState({ title: '', start: '', end: '' });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const set = (k: keyof typeof values) => (e: React.ChangeEvent<HTMLInputElement>) => {
    setValues((v) => ({ ...v, [k]: e.target.value }));
    // 고치는 즉시 그 입력의 오류만 지운다(6.5절)
    setErrors((prev) => Object.fromEntries(Object.entries(prev).filter(([key]) => key !== k)));
  };
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const next: Record<string, string> = {};
    if (!values.title) next.title = messageForFieldError({ field: 'title', code: 'REQUIRED' });
    if (!values.start) next.start = messageForFieldError({ field: 'start', code: 'REQUIRED' });
    if (values.end && values.start && values.end < values.start)
      next.end = messageForFieldError({ field: 'end', code: 'START_AFTER_END' });
    setErrors(next);
    if (Object.keys(next).length === 0) onSubmitted?.();
  };
  const items: ErrorSummaryItem[] = Object.entries(errors).map(([k, message]) => ({
    inputId: `f-${k}`,
    label: LABELS[k]!,
    message,
  }));
  return (
    <form onSubmit={submit} noValidate>
      <ErrorSummary errors={items} />
      <TextField
        id="f-title"
        label="제목"
        required
        value={values.title}
        onChange={set('title')}
        error={errors.title}
      />
      <TextField
        id="f-start"
        label="시작"
        value={values.start}
        onChange={set('start')}
        error={errors.start}
      />
      <TextField
        id="f-end"
        label="종료"
        hint="YYYY-MM-DD"
        value={values.end}
        onChange={set('end')}
        error={errors.end}
      />
      <Button type="submit" variant="primary">
        저장
      </Button>
    </form>
  );
}

describe('NFR-51 오류 요약과 필드별 안내', () => {
  // 제목은 비우고 종료가 시작보다 앞서게 입력해 2건 위반
  async function failTwice(user: ReturnType<typeof userEvent.setup>) {
    render(<TestForm />);
    await user.type(screen.getByLabelText('시작'), '2027-03-04');
    await user.type(screen.getByLabelText('종료'), '2027-03-01');
    await user.click(screen.getByRole('button', { name: '저장' }));
  }

  it('오류 2건이면 요약(건수와 항목)과 필드별 오류가 함께 보이고 입력값이 유지된다', async () => {
    const user = userEvent.setup();
    render(<TestForm />);
    // 제목·시작을 비운 채 종료만 입력해 2건 위반
    await user.type(screen.getByLabelText('종료'), '2027-03-01');
    await user.click(screen.getByRole('button', { name: '저장' }));
    const summary = screen.getByRole('alert');
    expect(summary).toHaveTextContent('입력 내용을 확인해 주세요 (2건)');
    expect(within(summary).getAllByRole('link')).toHaveLength(2);
    // 필드별 안내도 각 입력 바로 아래에 함께 보인다
    expect(screen.getByLabelText(/제목/)).toHaveAccessibleDescription('입력해 주세요.');
    expect(screen.getByLabelText('시작')).toHaveAccessibleDescription('입력해 주세요.');
    // 입력값이 유지된다
    expect(screen.getByLabelText('종료')).toHaveValue('2027-03-01');
  });

  it('요약 항목과 각 필드 아래 오류가 같은 문구이고 입력과 aria-describedby로 연결된다', async () => {
    const user = userEvent.setup();
    await failTwice(user);

    const summary = screen.getByRole('alert');
    expect(summary).toHaveTextContent('입력 내용을 확인해 주세요 (2건)');
    expect(within(summary).getByRole('link', { name: /제목: / })).toBeVisible();

    const title = screen.getByLabelText(/제목/);
    expect(title).toHaveAttribute('aria-invalid', 'true');
    expect(title).toHaveAccessibleDescription(
      messageForFieldError({ field: 'title', code: 'REQUIRED' }),
    );
    const end = screen.getByLabelText('종료');
    expect(end).toHaveAttribute('aria-invalid', 'true');
    expect(end).toHaveAccessibleDescription(/YYYY-MM-DD.*종료가 시작보다 앞설 수 없습니다\./);
    expect(
      within(summary).getByRole('link', { name: /종료: 종료가 시작보다 앞설 수 없습니다\./ }),
    ).toBeVisible();

    // 입력값 유지
    expect(end).toHaveValue('2027-03-01');
    expect(screen.getByLabelText('시작')).toHaveValue('2027-03-04');
  });

  it('요약 링크를 누르면 해당 필드로 포커스가 간다', async () => {
    const user = userEvent.setup();
    await failTwice(user);
    await user.click(screen.getByRole('link', { name: /종료:/ }));
    expect(screen.getByLabelText('종료')).toHaveFocus();
    await user.click(screen.getByRole('link', { name: /제목:/ }));
    expect(screen.getByLabelText(/제목/)).toHaveFocus();
  });

  it('요약 링크는 키보드(Enter)로도 동작한다', async () => {
    const user = userEvent.setup();
    await failTwice(user);
    screen.getByRole('link', { name: /제목:/ }).focus();
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText(/제목/)).toHaveFocus();
  });

  it('고치는 즉시 그 입력의 오류만 지워지고 입력값은 남는다', async () => {
    const user = userEvent.setup();
    await failTwice(user);
    await user.type(screen.getByLabelText(/제목/), '회의');
    expect(screen.getByLabelText(/제목/)).not.toHaveAttribute('aria-invalid');
    expect(screen.getByLabelText('종료')).toHaveAttribute('aria-invalid', 'true');
    // 남은 오류가 1건이면 요약은 사라지고 필드 오류만 남는다
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByText('종료가 시작보다 앞설 수 없습니다.')).toBeVisible();
    expect(screen.getByLabelText(/제목/)).toHaveValue('회의');
  });

  it('오류가 1건이면 요약 없이 필드 오류만 보인다', async () => {
    const user = userEvent.setup();
    render(<TestForm />);
    await user.type(screen.getByLabelText('시작'), '2027-03-04');
    await user.click(screen.getByRole('button', { name: '저장' }));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByLabelText(/제목/)).toHaveAccessibleDescription(
      messageForFieldError({ field: 'title', code: 'REQUIRED' }),
    );
    expect(screen.getByLabelText('시작')).toHaveValue('2027-03-04');
  });

  it('오류 문구는 색 없이도 보이도록 아이콘과 글자를 가진다', async () => {
    const user = userEvent.setup();
    await failTwice(user);
    const p = document.getElementById(fieldErrorId('f-title'))!;
    expect(p.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    expect(p.textContent).toBe(messageForFieldError({ field: 'title', code: 'REQUIRED' }));
  });

  it('오류 입력은 윤곽이 굵어지고 포커스 윤곽을 지우지 않는다', async () => {
    const user = userEvent.setup();
    await failTwice(user);
    const input = screen.getByLabelText(/제목/);
    expect(input.className).toContain('border-2');
    expect(input.className).toContain('focus-visible:outline-2');
    expect(input.className).not.toMatch(/outline-none/);
  });

  it('모두 고쳐 제출하면 완료를 알린다', async () => {
    const user = userEvent.setup();
    const done = vi.fn();
    render(<TestForm onSubmitted={done} />);
    await user.type(screen.getByLabelText(/제목/), '회의');
    await user.type(screen.getByLabelText('시작'), '2027-03-04');
    await user.click(screen.getByRole('button', { name: '저장' }));
    expect(done).toHaveBeenCalledTimes(1);
  });
});

describe('Button, TextField, FieldError', () => {
  it('처리 중 버튼은 글자가 바뀌고 눌러도 onClick이 호출되지 않는다', async () => {
    const onClick = vi.fn();
    render(
      <Button pending pendingLabel="저장 중" onClick={onClick}>
        저장
      </Button>,
    );
    const b = screen.getByRole('button', { name: '저장 중' });
    await userEvent.click(b);
    expect(onClick).not.toHaveBeenCalled();
    expect(b).toHaveAttribute('aria-disabled', 'true');
  });

  it('pendingLabel 없이 pending이면 원래 글자에 회전 아이콘을 둔다', () => {
    render(<Button pending>저장</Button>);
    expect(
      screen.getByRole('button', { name: '저장' }).querySelector('[data-icon="spinner"]'),
    ).not.toBeNull();
  });

  it.each(['primary', 'secondary', 'text', 'danger', 'dangerOutline'] as const)(
    '%s 변형은 포커스 윤곽 클래스를 가지고 기본 type은 button이다',
    (variant) => {
      render(<Button variant={variant}>라벨</Button>);
      const b = screen.getByRole('button');
      expect(b).toHaveAttribute('type', 'button');
      expect(b.className).toContain('focus-visible:outline-2');
    },
  );

  it('비활성 버튼은 disabled이고 클릭되지 않는다', async () => {
    const onClick = vi.fn();
    render(
      <Button disabled onClick={onClick}>
        저장
      </Button>,
    );
    await userEvent.click(screen.getByRole('button'));
    expect(onClick).not.toHaveBeenCalled();
    expect(screen.getByRole('button')).toBeDisabled();
  });

  it('TextField는 id를 만들고 필수 표시와 도움말을 연결한다', () => {
    render(<TextField label="이름" required hint="1~20자" />);
    const input = screen.getByLabelText(/이름/);
    expect(input).toBeRequired();
    expect(input).toHaveAttribute('aria-required', 'true');
    expect(input).toHaveAccessibleDescription('1~20자');
    expect(input).not.toHaveAttribute('aria-invalid');
  });

  it('FieldError는 지정한 id로 문구를 그린다', () => {
    render(<FieldError id="x-error">문구</FieldError>);
    expect(document.getElementById('x-error')).toHaveTextContent('문구');
  });

  it('ErrorSummary는 1건 이하면 아무것도 그리지 않는다', () => {
    const { container } = render(
      <ErrorSummary errors={[{ inputId: 'a', label: 'A', message: 'm' }]} />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});
