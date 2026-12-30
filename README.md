# Orión

Local-first Linux server management platform for monitoring, administration, diagnostics, and AI-assisted operations.

## User Guide

### For Users (Installing the Alpha)
1. Go to the [Releases page](https://github.com/juancaballo25/Orion/releases).
2. Download the `orionf_*.deb` file.
3. Install the package using your terminal:
   ```bash
   sudo dpkg -i orionf_*.deb
   ```
4. Access the application in your browser at: `http://127.0.0.1:4173`

### For Developers (Reviewing/Contributing)
1. Clone the repository:
   ```bash
   git clone https://github.com/juancaballo25/Orion.git
   cd Orion
   ```
2. Build the project:
   ```bash
   make build
   ```
3. Run the development version:
   ```bash
   make run
   ```

## Architecture
- `cmd/orionf/`: Main entry point.
- `internal/`: Core logic (AI, Diagnostics, Marketplace, Platform).
- `web/`: Frontend source code.
- `packaging/`: Debian and Systemd configuration.
