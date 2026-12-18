# Making the demo

`docs/demo.gif` and `docs/demo.png` are recorded with [vhs](https://github.com/charmbracelet/vhs)
from a made-up nginx. `setup.sh` **replaces `/etc/nginx`**, so run it only in a throwaway
container or VM, as root, with nginx, openssl, vhs and ngxsee installed:

```sh
./setup.sh                 # made-up sites, certificates and a running nginx
vhs demo.tape              # writes demo.gif
ffmpeg -ss 29.5 -i demo.gif -frames:v 1 demo.png
cp demo.gif demo.png ../../docs/
```
