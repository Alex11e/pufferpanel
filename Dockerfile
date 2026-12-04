###
# Builder container
###
FROM --platform=$BUILDPLATFORM node:22-alpine AS node

WORKDIR /build
COPY client .

RUN rm -rf /build/*/node_modules/ && \
    rm -rf /build/*/dist/

RUN yarn install && \
    yarn build

FROM --platform=$BUILDPLATFORM tonistiigi/xx AS xx

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder

ARG TARGETPLATFORM
ARG BUILDPLATFORM

RUN apk add clang lld bash
COPY --from=xx / /

ARG tags
ARG version=devel
ARG sha=devel

ENV CGO_ENABLED=1
ENV CGO_CFLAGS="-D_LARGEFILE64_SOURCE"

RUN mkdir -p /pufferpanel ~/go/bin && \
    CGO_ENABLED=0 GOBIN=~/go/bin go install github.com/swaggo/swag/cmd/swag@latest

WORKDIR /build/pufferpanel

COPY go.mod go.sum ./
RUN xx-go mod download && xx-go mod verify

COPY . .

RUN ~/go/bin/swag init --pd --md . -o web/swagger -g web/loader.go

COPY --from=node /build/frontend/dist /build/pufferpanel/client/frontend/dist

ARG curseforgeKey=''

RUN xx-apk add musl-dev gcc
RUN xx-go build -buildvcs=false -tags "$tags" -ldflags "-X 'github.com/pufferpanel/pufferpanel/v3/config.curseforgeKey=$curseforgeKey' -X 'github.com/pufferpanel/pufferpanel/v3.Hash=$sha' -X 'github.com/pufferpanel/pufferpanel/v3.Version=$version'" -o /pufferpanel/pufferpanel github.com/pufferpanel/pufferpanel/v3/cmd
# web/tests provisions Minecraft and Java from the internet. It is an
# integration suite, not a prerequisite for producing a runnable image.
RUN if [ "$BUILDPLATFORM" = "$TARGETPLATFORM" ]; then go test $(go list ./... | grep -v '/web/tests$'); fi
RUN xx-verify /pufferpanel/pufferpanel

###
# Generate final image
###

FROM alpine

RUN apk add --no-cache iproute2 qemu-img

EXPOSE 8080 5657
RUN mkdir -p /etc/pufferpanel && \
    mkdir -p /var/lib/pufferpanel /var/lib/pufferpanel/backups /var/lib/pufferpanel/servers /var/lib/pufferpanel/binaries /var/lib/pufferpanel/cache && \
    mkdir -p /var/log/pufferpanel
    #addgroup --system -g 1000 pufferpanel && \
    #adduser -D -H --home /var/lib/pufferpanel --ingroup pufferpanel -u 1000 pufferpanel && \
    #chown -R pufferpanel:pufferpanel /etc/pufferpanel /var/lib/pufferpanel /var/log/pufferpanel

ENV GIN_MODE=release \
    PUFFER_PLATFORM="docker" \
    PUFFER_DOCKER_ROOT="" \
    PUFFER_DOCKER_DISALLOWHOST=true

#COPY --from=builder --chown=pufferpanel:pufferpanel --chmod=755 /pufferpanel /pufferpanel/bin
#COPY --from=builder --chown=pufferpanel:pufferpanel --chmod=755 /build/pufferpanel/entrypoint.sh /pufferpanel/bin/entrypoint.sh
#COPY --from=builder --chown=pufferpanel:pufferpanel --chmod=755 /build/pufferpanel/config.docker.json /etc/pufferpanel/config.json
COPY --from=builder --chmod=755 /pufferpanel /pufferpanel/bin
COPY --from=builder --chmod=755 /build/pufferpanel/entrypoint.sh /pufferpanel/bin/entrypoint.sh
COPY --from=builder --chmod=755 /build/pufferpanel/config.docker.json /etc/pufferpanel/config.json

# A checkout created on Windows can contain CRLF line endings despite Git
# attributes. Normalize the runtime script inside the Linux image as a final
# safeguard, otherwise /bin/sh receives commands such as "run\r" and exits.
RUN sed -i 's/\r$//' /pufferpanel/bin/entrypoint.sh

VOLUME /etc/pufferpanel
VOLUME /var/lib/pufferpanel
VOLUME /var/log/pufferpanel

WORKDIR /var/lib/pufferpanel

#USER pufferpanel

# RUN /pufferpanel/bin/pufferpanel db upgrade

ENTRYPOINT ["sh", "/pufferpanel/bin/entrypoint.sh"]
