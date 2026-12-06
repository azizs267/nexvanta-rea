# Build context must contain only static linux/amd64 binaries built from this commit.
# No credentials, source tree, package downloads or production network configuration.
FROM scratch AS ingress
COPY ingress-lab /ingress-lab
USER 65532:65532
ENTRYPOINT ["/ingress-lab"]

FROM scratch AS worker
COPY worker-lab /worker-lab
USER 65532:65532
ENTRYPOINT ["/worker-lab"]
