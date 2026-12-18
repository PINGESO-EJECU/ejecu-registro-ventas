# syntax=docker/dockerfile:1.29
# node:22.22.0-alpine3.23
FROM --platform=$BUILDPLATFORM node@sha256:e4bf2a82ad0a4037d28035ae71529873c069b13eb0455466ae0bc13363826e34 AS build
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml .npmrc ./
COPY apps/web/package.json apps/web/package.json
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile --ignore-scripts
COPY apps/web/ apps/web/
ARG VITE_PRODUCTOS_DEMO=false
RUN VITE_PRODUCTOS_DEMO=$VITE_PRODUCTOS_DEMO pnpm --filter registro-ventas-web build

# golang:1.27.5-alpine3.25
FROM --platform=$BUILDPLATFORM golang@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS servidor
WORKDIR /src
COPY apps/web/spa-server/main.go .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/spa-server main.go

# static-debian13:nonroot
FROM gcr.io/distroless/static-debian13@sha256:f7f8f729987ad0fdf6b05eeeae94b26e6a0f613bdf46feea7fc40f7bd72953e6
COPY --from=servidor --chown=nonroot:nonroot /out/spa-server /app/spa-server
COPY --from=build --chown=nonroot:nonroot /src/apps/web/dist /srv
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/spa-server"]
