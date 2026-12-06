# syntax=docker/dockerfile:1

# akmesh as a container image, built from the released full binary.
#
# The tar.gz from a release carries this file next to the binary, so the image
# can be built without cloning anything:
#
#     tar xzf akmesh-v0.1.0-linux-amd64.tar.gz
#     cd akmesh-v0.1.0-linux-amd64
#     podman build -t akmesh:0.1.0 .
#     podman run --rm akmesh:0.1.0 ps
#
# Two stages, and the second one is scratch: the image is the binary and a
# forest of symlinks, nothing else. That only works because the release binary is
# static (CGO_ENABLED=0, stripped); a dynamically linked one would need a libc in
# the image.
#
# Build with the binary beside this file:
#   podman build -f Dockerfile -t akmesh:dev .

FROM alpine:3.20 AS rootfs

# The names the binary answers to are read from the binary itself - the same
# rule as scripts/make-image.sh: a hand-kept list would drift.
COPY akmesh /tmp/akmesh

RUN set -eu; \
	apk add --no-cache ca-certificates >/dev/null; \
	mkdir -p /rootfs/bin /rootfs/etc/ssl/certs /rootfs/tmp /rootfs/proc \
		/rootfs/sys /rootfs/dev /rootfs/root /rootfs/home; \
	cp /tmp/akmesh /rootfs/bin/akmesh; \
	chmod 0755 /rootfs/bin/akmesh; \
	names=$(/rootfs/bin/akmesh __akmesh_list_commands__ 2>&1 | sed -n 's/^ - //p'); \
	[ -n "$names" ] || { echo "no command names read from the binary" >&2; exit 2; }; \
	for n in $names; do ln -sf akmesh "/rootfs/bin/$n"; done; \
	count=$(printf '%s\n' "$names" | grep -c . || true); \
	[ "$count" -gt 50 ] || { echo "only $count names; the list changed shape" >&2; exit 2; }; \
	echo "$count names linked into /bin"; \
	printf 'root:x:0:0:root:/root:/bin/sh\nnobody:x:65534:65534:nobody:/nonexistent:/bin/sh\n' > /rootfs/etc/passwd; \
	printf 'root:!:19000:0:99999:7:::\nnobody:!:19000:0:99999:7:::\n' > /rootfs/etc/shadow; \
	chmod 0400 /rootfs/etc/shadow; \
	printf 'root:x:0:\nnobody:x:65534:\n' > /rootfs/etc/group; \
	printf '\\n (akmesh) \\l\n\n' > /rootfs/etc/issue; \
	printf '127.0.0.1\tlocalhost\n::1\t\tlocalhost\n' > /rootfs/etc/hosts; \
	printf '# The container runtime replaces this file when it hands out DNS servers.\nnameserver 1.1.1.1\n' > /rootfs/etc/resolv.conf; \
	printf '# Login shell start file; only read by "sh -l".\nPATH=/bin\nexport PATH\n' > /rootfs/etc/profile; \
	if [ -f /etc/ssl/certs/ca-certificates.crt ]; then \
		cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/; \
	else \
		echo "no CA bundle: curl and wget will fail on https" >&2; \
	fi; \
	chmod 1777 /rootfs/tmp

FROM scratch

COPY --from=rootfs /rootfs/ /

ENV PATH=/bin
LABEL org.opencontainers.image.title=akmesh
LABEL org.opencontainers.image.description="akmesh as a minimal userland"
LABEL org.opencontainers.image.licenses=BSD-3-Clause

# The same default as the image from scripts/make-image.sh: a shell.
CMD ["/bin/sh"]
