FROM mcr.microsoft.com/playwright:v1.58.2-noble
WORKDIR /suite
RUN npm install --no-audit --no-fund --ignore-scripts --save-exact @playwright/test@1.58.2
COPY playwright.config.js campaign.spec.js ./
CMD ["./node_modules/.bin/playwright", "test"]
