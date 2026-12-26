# Tailscale AWG on the 1.15 core

Port the existing Linux AWG feature branch onto the current launcher and the 1.15 daemon API. Keep profiles intact through import, editing, application and backup. A core without the AWG capability rejects application before any route or endpoint can be dropped. Preserve the local node identity and keep protected routes and DNS guarded while offline.

Use the existing connection link for the control detour. Add independent peer UDP and DERP dialers. Preserve the existing shared detour for older profiles and preserve forced-DERP behavior. Expose configured and applied transport separately from peer reachability.

Build an isolated Linux engineering bundle. Leave the installed executable, VPN, and profile directory outside the test.
