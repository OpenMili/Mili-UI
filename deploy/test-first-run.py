"""Exercise real installer prompts with a disposable TTY. Never log credentials."""
import os
from pathlib import Path
import pty
import re
import secrets
import select
import subprocess
import sys
import time


def docker(*args, **kwargs):
    return subprocess.check_output(['docker', *args], **kwargs)


def interact(name, answers):
    master, slave = pty.openpty()
    command = ['docker', 'exec', '-it', '-e', 'NO_COLOR=1', name,
               'sh', '/release/install.sh', '--local', '--lite']
    proc = subprocess.Popen(command, stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    output = bytearray()
    deadline = time.monotonic() + 90
    offset = 0
    try:
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 1)[0]:
                if proc.poll() is not None:
                    break
                continue
            try:
                part = os.read(master, 4096)
            except OSError:
                break
            if not part:
                break
            output.extend(part)
            if answers:
                prompt, value = answers[0]
                index = output.find(prompt.encode(), offset)
                if index >= 0:
                    offset = index + len(prompt.encode())
                    answers.pop(0)
                    # Let the program disable echo for secret input.
                    time.sleep(0.15)
                    os.write(master, (value + '\n').encode())
        if answers:
            raise RuntimeError('Installer stopped before prompt ' + answers[0][0])
        if proc.wait(timeout=5) != 0:
            raise RuntimeError('Installation failed')
        return output.decode().replace('\r', '')
    finally:
        os.close(master)
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)


def verify(release, core, image, mode):
    conflict = mode in ('custom', 'quick-https')
    container = docker('run', '-d', '--network', 'none', '--memory', '256m', '--memory-swap', '256m',
                       '--cpus', '1', '--pull=never', '-v', f'{release}:/release:ro',
                       '-v', f'{core}:/usr/local/bin/sing-box:ro', image, 'sleep', '180').decode().strip()
    try:
        prompts = [('Language [', ''), ('选择安装方式 [', '2' if mode.startswith('custom') else '')]
        if conflict:
            docker('exec', '-d', container, 'sh', '-c', 'nc -l -p 80 >/dev/null & nc -l -p 443 >/dev/null & wait')
        if mode == 'custom':
            password = secrets.token_hex(10) + r'$! a=b%\n'
            prompts += [('1/6', 'panel.example.test'), ('2/6', '9090'), ('2/6', '21681'),
                        ('3/6', 'my-panel'), ('4/6', 'qa-admin'), ('5/6', password),
                        ('再次输入密码', password), ('6/6', 'y')]
        elif mode == 'custom-defaults':
            prompts += [(f'{i}/6', '') for i in range(1, 7)]
        else:
            prompts += [('[y/N]', 'y' if conflict else '')]
        output = interact(container, prompts)
        url = re.search(r'面板地址 + (http://[^\s]+)', output)[1]
        user = re.search(r'^  管理员账号  (.+)$', output, re.M)[1]
        secret = re.search(r'^  管理员密码  (.+)$', output, re.M)[1]
        assert '443 端口已占用' not in output and '默认节点' not in output
        assert '创建首个节点' in output and 'Default-REALITY' not in output
        assert 'vless://' not in output and '/sub/' not in output
        if mode.startswith('quick'):
            assert '1/6' not in output and '4/6' not in output
        if conflict:
            assert '80 端口已占用' in output
        if mode == 'custom':
            assert url == 'http://panel.example.test:21681/my-panel' and user == 'qa-admin'
            assert secret == password
        else:
            assert re.fullmatch(r'mili_[a-z2-7]{6}', user)
            assert re.fullmatch(r'[2-9A-HJ-NP-Za-km-z]{14}', secret)
            assert re.fullmatch(r'http://127\.0\.0\.1:[1-5]\d{4}/[A-Za-z0-9_-]{16}', url)
        assert '── 登录信息' in output and '── 访问与端口' in output and '── 常用命令' in output
        assert 'mili info' in output and 'mili passwd' in output and output.count(secret) == 1
        info = docker('exec', container, 'mili', 'info').decode()
        assert url in info and user in info and secret not in info
        assert output.count(url) == 1 and 'PASSWORD=' not in output
        assert '默认节点' not in info and '管理员密码' not in info
        status = docker('exec', container, '/opt/openmili-vpn/openmili-panel', '--config',
                        '/etc/openmili-vpn/config.yaml', '--show-info').decode().splitlines()
        assert 'NODES_TOTAL=0' in status and 'SUBS_TOTAL=0' in status
        assert not any(line.startswith('NODE_PORT=') for line in status)
        docker('exec', '-i', container, '/opt/openmili-vpn/openmili-panel', '--config',
               '/etc/openmili-vpn/config.yaml', '--verify-admin-password', input=(secret + '\n').encode())
        local = url.replace('panel.example.test', '127.0.0.1')
        assert b'id="root"' in docker('exec', container, 'curl', '-fsS', local)
        assert b'"core":"applied"' in docker('exec', container, 'curl', '-fsS', local.rsplit('/', 1)[0] + '/api/v1/health')
        print('First run passed:', mode)
    finally:
        docker('rm', '-f', container)


if __name__ == '__main__':
    for mode in ('quick', 'quick-https', 'custom', 'custom-defaults'):
        verify(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve(), sys.argv[3], mode)
