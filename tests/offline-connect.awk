# Read strace address metadata in the disconnected QA container.
# The only permitted Internet socket peer for the server is its
# hardwired loopback PostgreSQL address. Reject unparsed destinations.
# No raw line, path or target address is copied to the host.
/<\.\.\. (connect|sendto|sendmsg|sendmmsg) resumed>/ { next }
/(connect|sendto|sendmsg|sendmmsg)\(/ {
    if ($0 ~ /sendmmsg\(/) { unexplained++; next }
    if ($0 ~ /sa_family=AF_UNIX/) { local_sockets++; next }
    if ($0 ~ /sa_family=AF_INET, sin_port=htons\(5432\), sin_addr=inet_addr\("127\.0\.0\.1"\)/) { postgres++; next }
    if ($0 ~ /sendto\(.*NULL, 0\)/ || ($0 ~ /sendmsg\(/ && $0 ~ /msg_name=NULL/)) { connected++; next }
    unexplained++
    next
}
/^ *[0-9]+ +--- / || /^ *[0-9]+ +\+\+\+ / { next }
NF { unexplained++ }
END { print postgres+0,local_sockets+0,connected+0,unexplained+0 }
