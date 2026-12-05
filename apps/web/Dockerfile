FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:24-alpine AS build
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ARG API_INTERNAL_URL=http://api:8080
# Build-time switch for the articles section (admin menu); empty = off.
ARG NEXT_PUBLIC_ARTICLES=
ENV NEXT_TELEMETRY_DISABLED=1 API_INTERNAL_URL=$API_INTERNAL_URL NEXT_PUBLIC_ARTICLES=$NEXT_PUBLIC_ARTICLES
# Cached public pages are first rendered here, so they need the address and
# site information the server uses (canonical links, footer, contacts page).
# Build stage only: the runtime image reads them from its own environment.
ARG APP_URL= CONTACT_EMAIL= CONTACT_PHONE= CONTACT_TELEGRAM= LEGAL_NAME= LEGAL_INN= LEGAL_OGRN= LEGAL_ADDRESS=
ENV APP_URL=$APP_URL CONTACT_EMAIL=$CONTACT_EMAIL CONTACT_PHONE=$CONTACT_PHONE CONTACT_TELEGRAM=$CONTACT_TELEGRAM \
    LEGAL_NAME=$LEGAL_NAME LEGAL_INN=$LEGAL_INN LEGAL_OGRN=$LEGAL_OGRN LEGAL_ADDRESS=$LEGAL_ADDRESS
# public/ may be empty, and git does not keep empty folders: a fresh clone has none.
# Build copies of cached pages were rendered without the API (fallback data).
# Next.js judges their age by file time: dated in the past, the first request
# (deploy warm-up) regenerates them instead of serving them for a minute.
# Dated here, before the copy below (COPY keeps file times), so the runtime
# image has no second layer with copies of every page.
# Checked in CI by infra/ops/check-web-image.sh.
RUN mkdir -p public && npm run build \
    && find .next/standalone/.next/server/app -name '*.html' -exec touch -d '1970-01-02 00:00:00' {} +

FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
# The site runs `node server.js`; npm and its bundled packages are not needed
# at runtime and only add known vulnerabilities to the image.
RUN apk upgrade --no-cache && rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
    /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
