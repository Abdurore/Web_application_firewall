# Stage 1: build the static app. No token is needed or available here.
FROM node:22.22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# Stage 2: serve it with nginx. ADMIN_TOKEN and ADMIN_API come from the environment at
# container start and are substituted into the template (see nginx.conf.template).
FROM nginx:1.28-alpine
# Only substitute our two variables, so nginx's own $host, $uri etc. are left alone.
ENV NGINX_ENVSUBST_FILTER="^ADMIN_(TOKEN|API)$"
RUN rm /etc/nginx/conf.d/default.conf
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
