FROM golang:1.23-alpine AS build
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
EXPOSE 8080
ENTRYPOINT ["pul"]
CMD ["start", ":8080"]
