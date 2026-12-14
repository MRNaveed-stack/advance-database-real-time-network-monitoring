# RMS diagrams

These figures describe the current implementation and local deployment. Go has no classes; class-style diagrams use boxes for structs, interfaces, processes, and service functions.

Each Mermaid file ending in .mmd is editable source. A paired SVG is the vector figure, and a PNG is the raster export. The SVG layouts are kept aligned with the Mermaid sources. Inkscape 1.4.4 was already installed on the workstation; no new export tool was installed. PNGs were exported from the SVGs with Inkscape.

| Subject | Mermaid | SVG | PNG |
|---|---|---|---|
| Local deployment block | [deployment-local.mmd](deployment-local.mmd) | [deployment-local.svg](deployment-local.svg) | [deployment-local.png](deployment-local.png) |
| Go API services | [go-runtime.mmd](go-runtime.mmd) | [go-runtime.svg](go-runtime.svg) | [go-runtime.png](go-runtime.png) |
| Go domain structs | [go-domain.mmd](go-domain.mmd) | [go-domain.svg](go-domain.svg) | [go-domain.png](go-domain.png) |
| Go collectors | [go-collectors.mmd](go-collectors.mmd) | [go-collectors.svg](go-collectors.svg) | [go-collectors.png](go-collectors.png) |
| Core MongoDB collections | [mongodb-core-erd.mmd](mongodb-core-erd.mmd) | [mongodb-core-erd.svg](mongodb-core-erd.svg) | [mongodb-core-erd.png](mongodb-core-erd.png) |
| Supporting MongoDB collections | [mongodb-operations-erd.mmd](mongodb-operations-erd.mmd) | [mongodb-operations-erd.svg](mongodb-operations-erd.svg) | [mongodb-operations-erd.png](mongodb-operations-erd.png) |

Edit Mermaid and SVG together so labels and relationships remain aligned. A PNG can be re-exported with the already-installed Inkscape executable:

~~~powershell
& "$env:ProgramFiles\Inkscape\bin\inkscape.com" .\docs\diagrams\deployment-local.svg --export-type=png --export-filename=.\docs\diagrams\deployment-local.png --export-width=1600
~~~

Repeat with the desired source/output names. No Mermaid renderer was installed, so the PNG is exported from the paired SVG rather than rendered directly from Mermaid.