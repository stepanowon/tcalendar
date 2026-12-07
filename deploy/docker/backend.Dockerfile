# Go 애플리케이션 이미지(serve, migrate 모드). 빌드 컨텍스트는 backend/ 이다.
FROM golang:1.27.4-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/tcalendar ./cmd/tcalendar

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
RUN adduser -D -u 10001 app
COPY --from=build /out/tcalendar /usr/local/bin/tcalendar
USER app
ENTRYPOINT ["tcalendar"]
CMD ["serve"]
