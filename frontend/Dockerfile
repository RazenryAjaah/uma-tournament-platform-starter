FROM node:22-alpine AS deps
WORKDIR /srv/web
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine AS builder
WORKDIR /srv/web
ARG NEXT_PUBLIC_API_BASE_URL=same-origin
ARG NEXT_PUBLIC_WS_BASE_URL=
ENV NEXT_PUBLIC_API_BASE_URL=${NEXT_PUBLIC_API_BASE_URL}
ENV NEXT_PUBLIC_WS_BASE_URL=${NEXT_PUBLIC_WS_BASE_URL}
ENV NEXT_TELEMETRY_DISABLED=1
COPY --from=deps /srv/web/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:22-alpine AS runner
WORKDIR /srv/web
ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
ENV HOSTNAME="0.0.0.0"
ENV PORT=3000
RUN addgroup -S appgroup && adduser -S appuser -G appgroup
COPY --from=builder --chown=appuser:appgroup /srv/web/public ./public
COPY --from=builder --chown=appuser:appgroup /srv/web/.next/standalone ./
COPY --from=builder --chown=appuser:appgroup /srv/web/.next/static ./.next/static
USER appuser
EXPOSE 3000
CMD ["node", "server.js"]
