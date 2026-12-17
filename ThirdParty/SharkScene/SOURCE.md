# ASCII shark scene

Sharkode uses the World and AsciiRenderer modules from [stackedlol/ascii-sharks](https://github.com/stackedlol/ascii-sharks/tree/fff1af0a4d1ba6315d02982bd904b83ca016a14e), copyright 2026 drewdi, under the MIT license. The scene entry point sets the species, viewport density, frame budget and pause behavior. The bundled offline HTML includes the original license. To regenerate it, run `build.sh /path/to/ascii-sharks` with esbuild available.

Apple platforms load the same offline HTML from Ocean.dataset into WKWebView. All three platforms run the articulated World simulation. Apple also ships the MIT notice in SharkLicense.dataset.

The four sharks are a great hammerhead, mako, tiger and thresher. The scene omits prey fish and uses finer cells, subdued pigments and a translucent edge.

On resize, the simulation retains each shark and scales its spine, body length and orbit to the new viewport. The animation advances on positive animation-frame intervals only. When an iPhone window preview leaves just a narrow strip for the ocean, the view clips the scene instead of shrinking every shark to the grid size.
