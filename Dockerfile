FROM golang:1.27-alpine AS build
RUN apk add --no-cache build-base bash

WORKDIR /src

# Pre-copy/cache go.mod for pre-downloading dependencies and only redownloading them in subsequent builds if they change
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .
RUN SKIP_TESTS=1 OUT=/out/wichtelbot bash scripts/build.sh

FROM alpine:3.25

WORKDIR /usr/src/wichtelbot
COPY --from=build /out/wichtelbot /usr/local/bin/wichtelbot
COPY templates ./templates
COPY static ./static
COPY snippets.json ./

# mount .env and db/ here, see scripts/docker.sh
VOLUME ["/usr/src/wichtelbot/db"]
EXPOSE 8000

ENTRYPOINT ["wichtelbot"]
CMD ["prod"]
