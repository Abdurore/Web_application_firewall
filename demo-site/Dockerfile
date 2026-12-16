# node:sqlite needs Node >= 22.13 to work without flags.
FROM node:22.13-alpine
WORKDIR /app
COPY package.json ./
RUN npm install --omit=dev
COPY . .
# Reachable from the gateway container. Compose publishes no host port for this service.
ENV HOST=0.0.0.0
EXPOSE 3000
CMD ["node", "server.js"]
