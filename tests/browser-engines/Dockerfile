# QA only. Match the staged Firefox and WebKit driver to the test base.
# Keep the main test runner, dependencies and Chromium controls unchanged.
ARG QA_BROWSER=healthctl-1-qa:browser-local
FROM ${QA_BROWSER}
COPY package.json package-lock.json /qa-engines/
RUN PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 npm ci --prefix /qa-engines --ignore-scripts --omit=optional --no-audit --no-fund
