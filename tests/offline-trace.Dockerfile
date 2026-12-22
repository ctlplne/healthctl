# QA layer only. Build this on a staging host, before isolation.
ARG CORE=healthctl-1-qa:hospital-032
FROM ${CORE}
USER 0:0
RUN apt-get update && apt-get install -y --no-install-recommends strace && dpkg-query -W strace && rm -rf /var/lib/apt/lists/*
COPY tests/offline-connect.awk /offline-connect.awk
USER 65532:65532
# Empty string limit suppresses buffers. Only network destination syscalls
# are observed. Output lives exclusively on the disposable tmpfs.
ENTRYPOINT ["/usr/bin/strace","-f","-qq","-s","0","-e","trace=connect,sendto,sendmsg,sendmmsg","-o","/tmp/offline.calls","/app"]
