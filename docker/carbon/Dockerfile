# gnoprove's second checker: Carbon (and Silicon) from the ViperTools bundle (viper-ide v.26.08-release),
# layered on the pinned Gobra image already in use (Ubuntu 24.04 + Java), extracted on the host.
# Boogie is the bundle's self-contained .NET build; Z3 the bundle's.
FROM ghcr.io/viperproject/gobra@sha256:866c80ba6435841e106896f414a4a38cda71e4bb85de25e9bd00bc2d718843f4
ENV DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1
COPY viper /viper
RUN chmod +x /viper/boogie/Binaries/Boogie /viper/z3/bin/z3
ENTRYPOINT ["java"]
