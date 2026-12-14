import type { LiveConnection, ProxyNode } from '@/types/panel';

// Current servers return nodeId. Older servers only reported the display name.
// Do not attribute a connection to a node when more than one name matches.
export function indexConnections(nodes: ProxyNode[], connections: LiveConnection[]) {
  const labels = new Map<string, string | null>();
  for (const node of nodes) {
    for (const label of [node.remark, node.tag]) {
      if (!label) continue;
      const previous = labels.get(label);
      labels.set(label, previous === undefined || previous === node.id ? node.id : null);
    }
  }
  const indexed = new Map<string, LiveConnection[]>();
  for (const connection of connections) {
    const id = connection.nodeId || labels.get(connection.entryLabel);
    if (!id) continue;
    const list = indexed.get(id);
    if (list) list.push(connection);
    else indexed.set(id, [connection]);
  }
  return indexed;
}

export function protocolName(protocol: ProxyNode['protocol']) {
  return {
    'vless-reality': 'VLESS',
    hysteria2: 'HY2',
    'shadowsocks-2022': 'SS2022',
    socks5: 'SOCKS5',
    vmess: 'VMess',
    http: 'HTTP',
    trojan: 'Trojan',
  }[protocol];
}
