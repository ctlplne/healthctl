# Local QA only. Reuse the disposable Debian observer without installing
# tools in the browser, database or any application release image.
ARG OBSERVER=scratch
ARG BROWSER=scratch
ARG DATABASE=scratch
FROM ${OBSERVER} AS instrument
USER 0:0
RUN set -eu; mkdir /counter; cp /usr/bin/strace /counter/; \
    cp -L /lib/*-linux-gnu/libc.so.6 /counter/; \
    cp -L /lib/*-linux-gnu/ld-linux-*.so.* /counter/loader; \
    /counter/loader --library-path /counter /counter/strace -V
COPY tests/runtime-observe.awk /counter/
COPY --chmod=755 tests/runtime-observe.sh /counter/

FROM ${BROWSER} AS browser
COPY --from=instrument /counter /counter
ENTRYPOINT ["/counter/runtime-observe.sh","browser"]

FROM ${DATABASE} AS database
COPY --from=instrument /counter /counter
USER postgres
ENTRYPOINT ["/counter/runtime-observe.sh","database","/usr/local/bin/docker-entrypoint.sh","postgres","-c","listen_addresses=127.0.0.1"]
