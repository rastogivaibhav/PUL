FROM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go build -o /out/pul ./cmd/pul

FROM alpine:3.20
RUN adduser -D pul
USER pul
WORKDIR /home/pul
COPY --from=build /out/pul /usr/local/bin/pul
COPY --from=build /src/pul-integrations /opt/pul/integrations
ENV PUL_PACKS_DIR=/opt/pul/integrations
# Container networking is an explicit exception; start still requires operator token.
ENV PUL_ALLOW_NETWORK_LISTEN=true
EXPOSE 8080
ENTRYPOINT ["pul"]
CMD ["start", ":8080"]
