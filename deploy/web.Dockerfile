FROM node:22-alpine AS build
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web .
# The /docs pages are built from the repository's Markdown.
COPY docs /docs
ARG QUIRKETTLE_SITE_URL=
ENV QUIRKETTLE_API=http://api:8787 QUIRKETTLE_STANDALONE=1
RUN npm run build

FROM node:22-alpine
WORKDIR /app
COPY --from=build /src/.next/standalone ./
COPY --from=build /src/.next/static ./.next/static
ENV HOSTNAME=0.0.0.0 PORT=3000
USER node
CMD ["node", "server.js"]
