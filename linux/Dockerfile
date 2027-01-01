FROM golang:1.27.3-trixie

# wayland, xkbcommon, wayland-cursor and libdecor are dlopened, the -dev
# packages are only for wayland-scanner and the test input client
RUN apt-get update && apt-get install -y --no-install-recommends \
      pkg-config \
      libvulkan-dev mesa-vulkan-drivers vulkan-tools vulkan-validationlayers \
      libwayland-dev libwayland-bin wayland-protocols libxkbcommon-dev \
      libwayland-client0 libwayland-cursor0 libxkbcommon0 libdecor-0-0 \
      sway grim wl-clipboard jq adwaita-icon-theme \
      libasound2-dev \
      chromium nodejs fonts-dejavu-core \
      desktop-file-utils imagemagick \
      binutils bc \
 && rm -rf /var/lib/apt/lists/*

ENV CHROME_BIN=/usr/bin/chromium \
    GOFLAGS=-buildvcs=false

WORKDIR /caution
