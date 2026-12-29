# Runs on a node as root and prints the counters of Xray as JSON. Arguments: this name, the program and its socket.
exec "$2" api statsquery "--server=unix:$3" -pattern 'user>>>'
