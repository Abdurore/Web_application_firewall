# node:sqlite needs Node >= 22.13 to work without flags.
FROM node:22.13-alpine
WORKDIR /app
COPY package.json ./
RUN npm install --omit=dev
COPY . .
EXPOSE 3000
CMD ["node", "server.js"]
