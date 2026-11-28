FROM mitmproxy/mitmproxy:12.2.1

RUN mkdir -p /home/mitmproxy/.mitmproxy /data/flows /data/logs /opt/netscope
COPY requirements.txt /opt/netscope/requirements.txt
RUN pip install --no-cache-dir -r /opt/netscope/requirements.txt
COPY netscope /opt/netscope/netscope
COPY config /opt/netscope/config
ENV PYTHONPATH=/opt/netscope
ENV NETSCOPE_CONFIG_FILE=/opt/netscope/config/config.example.yaml
WORKDIR /data
USER mitmproxy
ENTRYPOINT ["mitmdump"]
CMD ["--mode", "transparent", "--listen-host", "0.0.0.0", "--listen-port", "8080", "--showhost", "--set", "confdir=/home/mitmproxy/.mitmproxy", "--set", "termlog_verbosity=info", "-w", "/data/flows/capture.mitm", "-s", "/opt/netscope/netscope/addon/main.py"]
