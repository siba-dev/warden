# syntax=docker/dockerfile:1
# A mixin's layers overlay the workload, so start from scratch and add only the script.
FROM scratch
COPY --chmod=755 bin/probe-kit /usr/local/bin/probe-kit
