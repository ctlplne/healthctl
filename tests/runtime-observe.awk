# Aggregate only. Unknown destinations, failed attempts and unparsed lines
# fail the rehearsal. A socket call is evidence the observer was active.
# Compare in memory with only this disconnected container's own resolver
# settings. Never print addresses or allow any match through the gate.
BEGIN {
    if (resolverFile != "") {
        while ((getline config < resolverFile) > 0) {
            sub(/^[ \t]+/, "", config)
            if (split(config, fields, /[ \t]+/) >= 2 && fields[1] == "nameserver")
                nameservers[fields[2]] = 1
        }
        close(resolverFile)
    }
}
/<\.\.\. (socket|connect|sendto|sendmsg|sendmmsg) resumed>/ { next }
/socket\(/ {
    opened++
    if ($0 ~ / = [0-9]+$/) {
        fd=$NF
        kind[$1,fd]=($0 ~ /SOCK_DGRAM/) ? "datagram" : (($0 ~ /SOCK_STREAM/) ? "stream" : "other")
    }
    next
}
/(connect|sendto|sendmsg|sendmmsg)\(/ {
    if ($0 ~ /sendmmsg\(/) { batch++; next }
    if ($0 ~ /sa_family=AF_UNIX/) { local_sockets++; next }
    if ($0 ~ /sa_family=AF_NETLINK/ && $0 ~ /nl_pid=0,/) { kernel++; next }
    if (role=="browser" && $0 ~ /sa_family=AF_INET, sin_port=htons\(8080\), sin_addr=inet_addr\("127\.0\.0\.1"\)/) { app++; next }
    # A split syscall still gives the entire destination before the marker.
    # A missing destination (NULL pointer and length zero) is connected I/O.
    if ($0 ~ /sendto\(.*NULL, 0(\)| <unfinished \.\.\.>$)/ || ($0 ~ /sendmsg\(/ && $0 ~ /msg_name=NULL/)) { connected++; next }
    if ($0 ~ /sa_family=AF_INET6?/) {
        non_app++
        if ($0 ~ /inet_addr\("127\.0\.0\.1"\)/) local4++
        if ($0 ~ /inet_pton\(AF_INET6, "::1"/) local6++
        if ($0 ~ /inet_addr\("0\.0\.0\.0"\)/) any4++
        if ($0 ~ /inet_pton\(AF_INET6, "::"/) any6++
        if (role=="database" && $0 ~ /connect\(/) {
            fd=$0
            sub(/^.*connect\(/,"",fd)
            sub(/,.*/,"",fd)
            port=$0
            sub(/^.*port=htons\(/,"",port)
            sub(/\).*/,"",port)
            if ($0 ~ /inet_addr\("0\.0\.0\.0"\)|inet_pton\(AF_INET6, "::"/ && port ~ /^[0-9]+$/)
                print "LOCAL-CHECK",kind[$1,fd],"port",port,"success",($0 ~ / = 0$/ ? 1 : 0)
        }
        if ($0 ~ /port=htons\(5432\)/) database++
        if ($0 ~ /port=htons\(53\)/ && $0 ~ /inet_addr\("127\.0\.0\.1"\)/) resolver++
        if ($0 ~ /ENETUNREACH|EHOSTUNREACH/) unroutable++
        if ($0 ~ /port=htons\(53\)/) {
            dns++
            for (host in nameservers) {
                if (index($0, "inet_addr(\"" host "\")") || index($0, "inet_pton(AF_INET6, \"" host "\"")) {
                    configured++
                    break
                }
            }
        }
        else if ($0 ~ /port=htons\(443\)/) {
            tls++
            # Compare with Chromium's published IPv6 reachability target.
            if ($0 ~ /connect\(/ && index($0, "inet_pton(AF_INET6, \"2001:4860:4860::8888\"")) probeAddress++
        }
        else if ($0 ~ /port=htons\(80\)/) http++
        else if ($0 ~ /port=htons\(0\)/) zero++
        else other++
        next
    }
    if ($0 ~ /sendmsg\(/) {
        msg++
        if ($0 ~ /<unfinished \.\.\.>/) splitMessage++
        else if ($0 ~ /sa_family=/) familyMessage++
        else if ($0 ~ /msg_name=/) namedMessage++
        else if ($0 ~ / = -1 /) failedMessage++
        else opaqueMessage++
    }
    else if ($0 ~ /sendto\(/) {
        datagram++
        if ($0 ~ /NULL, 0 <unfinished \.\.\.>/) incomplete++
        else if ($0 ~ /NULL, [0-9]+\)/) nullAddress++
        else if ($0 ~ /sa_family=/) family++
        else if ($0 ~ /<unfinished \.\.\.>/) partial++
        else opaque++
    }
    else if ($0 ~ /connect\(/) peer++
    else rest++
    unknown++
    next
}
/^ *([0-9]+ +)?--- / || /^ *([0-9]+ +)?\+\+\+ / { next }
NF {
    unknown++; unmatched++
    if ($0 ~ /resumed>/) resumed++
    else if ($0 ~ /superseded|detached|execve|Process/) {
        # Diagnostics only. Count even a recognizable process message as
        # unknown above. Never copy process names, arguments or identifiers.
        process++
        if ($0 ~ /superseded/) replaced++
        else if ($0 ~ /detached/) detached++
        else if ($0 ~ /execve/) execution++
        else notice++
    }
    else if ($0 ~ /SIG[A-Z]+/) signals++
    else if ($0 ~ /unfinished/) unfinished++
    else unparsed++
}
END {
    if (non_app) print "TARGETS resolverMatches",configured+0,"probeMatches",probeAddress+0,"loopbackVfour",local4+0,"loopbackVsix",local6+0,"anyVfour",any4+0,"anyVsix",any6+0,"database",database+0,"localDns",resolver+0,"unreachable",unroutable+0
    if (process) print "PROCESS superseded",replaced+0,"detached",detached+0,"execution",execution+0,"notice",notice+0
    if (unmatched) print "UNPARSED resumed",resumed+0,"process",process+0,"signal",signals+0,"unfinished",unfinished+0,"other",unparsed+0
    if (msg) print "MESSAGE unfinished",splitMessage+0,"otherFamily",familyMessage+0,"named",namedMessage+0,"failed",failedMessage+0,"opaque",opaqueMessage+0
    if (datagram) print "DATAGRAM unfinishedNull",incomplete+0,"otherNull",nullAddress+0,"otherFamily",family+0,"partial",partial+0,"unparsed",opaque+0
    if (non_app || unknown) print "GROUPS dns",dns+0,"https",tls+0,"http",http+0,"zero",zero+0,"other",other+0,"message",msg+0,"datagram",datagram+0,"connect",peer+0,"otherCall",rest+0,"unparsed",unmatched+0
    print "OBSERVED",role,"sockets",opened+0,"application",app+0,"unix",local_sockets+0,"kernel",kernel+0,"connected",connected+0,"otherPeer",non_app+0,"batch",batch+0,"unknown",unknown+0
    if ((role!="browser" && role!="database") || !opened || (role=="browser" && !app) || non_app || batch || unknown) exit 1
}
