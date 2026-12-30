# Security Policy

## Overview
Orión is designed as a local-first administration tool. Security is based on the principle of least privilege and local isolation.

## Security Boundaries
- **Network:** The service binds only to `127.0.0.1` (localhost). It is not accessible from the network unless configured otherwise by the user.
- **Authentication:** Orión does not implement a central login system. Access relies on local system user permissions.
- **Privileges:** The background service runs unprivileged as a dedicated `orionf` user. Administrative actions (systemd, Docker) require the operator's system-level authorization (PolicyKit or group membership).
- **Credential Storage:** Orión does not store user credentials.

## Reporting Vulnerabilities
If you find a security issue, please open an issue in this repository or contact the maintainer directly if sensitive.
