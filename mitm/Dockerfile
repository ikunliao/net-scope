FROM mitmproxy/mitmproxy:12.2.1

RUN mkdir -p /home/mitmproxy/.mitmproxy /data/flows /data/logs
WORKDIR /data
ENTRYPOINT ["mitmdump"]
CMD ["--mode", "transparent", "--listen-host", "0.0.0.0", "--listen-port", "8080", "--set", "confdir=/home/mitmproxy/.mitmproxy", "--set", "save_stream_file=/data/flows/flows.mitm", "--set", "showhost=true"]
