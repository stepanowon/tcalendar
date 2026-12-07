# Next.js 개발 서버 이미지(로컬 전용). 빌드 컨텍스트는 frontend/ 이다.
# 소스는 Compose가 bind mount하고 node_modules는 이미지 안의 것을 쓴다.
FROM node:24.23.0-alpine3.24@sha256:da569d43a16b0fb87cfd57abdbf55e8bf7175a19683ebca4328bbddb68061a4c
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci
EXPOSE 3000
CMD ["npm", "run", "dev", "--", "--hostname", "0.0.0.0", "--port", "3000"]
