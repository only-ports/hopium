# docker build --build-context placebo=../placebo -t hopium .
FROM --platform=$BUILDPLATFORM node:24-alpine AS pages
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS program
WORKDIR /src/hopium
COPY --from=placebo . /src/placebo
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=pages /src/web/dist web/dist
ARG VERSION=dev TARGETOS TARGETARCH
RUN PAGES_ARE_BUILT=yes VERSION=$VERSION GOOS=$TARGETOS GOARCH=$TARGETARCH ./build.sh && mkdir -p /data/.cache

# No shell and nothing else to keep up to date: the program, certificates and an ordinary user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=program /src/hopium/build/hopium /usr/local/bin/hopium
COPY --from=program --chown=nonroot:nonroot /data /data
ENV HOPIUM_LISTEN=0.0.0.0:8737 HOPIUM_COMMAND="docker exec hopium hopium" XDG_CACHE_HOME=/data/.cache
WORKDIR /data
VOLUME /data
EXPOSE 8737
ENTRYPOINT ["hopium"]
CMD ["serve"]
