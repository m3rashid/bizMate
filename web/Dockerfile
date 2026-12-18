FROM node:26-alpine AS base
RUN npm install -g pnpm@11
WORKDIR /app

FROM base AS deps
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile

FROM base AS builder
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# baked into the static bundle at build time: there is no server to read env at runtime
ARG VITE_BACKEND_API
ENV VITE_BACKEND_API=$VITE_BACKEND_API
RUN pnpm build

FROM caddy:2-alpine AS runner
COPY --from=builder /app/dist/client /srv
COPY Caddyfile /etc/caddy/Caddyfile
EXPOSE 3000
