"""Oracle tests: the built app vs a real pysiaalarm receiver.

pysiaalarm is the reference Python implementation of a SIA DC-09 receiver —
the same library many real monitoring integrations run. These tests start a
real receiver on an ephemeral port, drive the actual built binary through its
HTTP API (the exact code path the GUI uses), and assert the receiver's
ACK/NAK verdicts. If these pass, the app speaks DC-09 the way an ARC hears it.

Run:  SIA_SIM_BIN=path/to/sia-dc09-panel-simulator python -m pytest oracle/
"""
from __future__ import annotations

import json
import os
import socket
import subprocess
import time
import urllib.request

import pytest
from pysiaalarm import SIAAccount, SIAClient
from pysiaalarm.event import SIAEvent
from pysiaalarm.utils import CommunicationsProtocol

BIN = os.environ.get("SIA_SIM_BIN", "./sia-dc09-panel-simulator")
ACCOUNT = "AAA"


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@pytest.fixture(scope="module")
def app():
    """The real built binary, serving its HTTP API on an ephemeral port."""
    port = _free_port()
    proc = subprocess.Popen(
        [BIN, "--no-browser", "--listen", f"127.0.0.1:{port}"],
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
    )
    url = f"http://127.0.0.1:{port}"
    for _ in range(50):  # wait for the server to come up
        try:
            urllib.request.urlopen(url + "/api/settings", timeout=1)
            break
        except OSError:
            time.sleep(0.1)
    else:
        proc.kill()
        pytest.fail("app did not start")
    yield url
    proc.kill()
    proc.wait()


def api(app_url: str, path: str, payload: dict) -> dict:
    req = urllib.request.Request(
        app_url + path, data=json.dumps(payload).encode(), method="POST")
    with urllib.request.urlopen(req, timeout=30) as resp:
        return json.load(resp)


class Receiver:
    """A real pysiaalarm receiver collecting events."""

    def __init__(self, protocol=CommunicationsProtocol.TCP, key=None):
        self.port = _free_port()
        self.events: list[SIAEvent] = []
        self.client = SIAClient(
            "127.0.0.1", self.port, [SIAAccount(ACCOUNT, key)],
            self.events.append, protocol=protocol)

    def __enter__(self):
        self.client.__enter__()
        time.sleep(0.5)  # let it bind
        return self

    def __exit__(self, *exc):
        return self.client.__exit__(*exc)


def send(app_url, rx, **kw):
    payload = {"host": "127.0.0.1", "port": rx.port, "transport": "tcp",
               "account": ACCOUNT, **kw}
    return api(app_url, "/api/send", payload)


# ------------------------------------------------------------------ tests
def test_event_frame_acked_and_parsed(app):
    with Receiver() as rx:
        entry = send(app, rx, code="BA", zone="3")
        assert entry["result"]["kind"] == "ACK", entry
        assert entry["result"]["latencyMs"] > 0
        time.sleep(0.3)
        assert len(rx.events) == 1
        ev = rx.events[0]
        assert ev.account == ACCOUNT
        assert ev.code == "BA"
        assert ev.ri == "3"


def test_crc_parity_with_pysiaalarm(app):
    """The CRC the app computes matches pysiaalarm's reference CRC."""
    with Receiver() as rx:
        sent = send(app, rx, code="FA", zone="12")["result"]["sent"]
    body = sent[9:-1]  # \n + 4 crc + 4 len ... \r
    assert sent[1:5] == SIAEvent._crc_calc(body)
    assert sent[5:9] == f"{len(body):04X}"


def test_null_heartbeat_acked(app):
    with Receiver() as rx:
        entry = send(app, rx, code="NULL")
        assert entry["result"]["kind"] == "ACK", entry


def test_wrong_account_naked(app):
    with Receiver() as rx:
        entry = send(app, rx, code="BA", zone="1", account="BAD1")
        assert entry["result"]["kind"] == "NAK", entry


def test_udp_transport(app):
    with Receiver(CommunicationsProtocol.UDP) as rx:
        entry = send(app, rx, code="BA", zone="9", transport="udp")
        assert entry["result"]["kind"] == "ACK", entry


def test_adm_cid_acked_and_mapped(app):
    """ADM-CID (Contact ID over DC-09): burglary zone 3 -> CID 1130/003."""
    with Receiver() as rx:
        entry = send(app, rx, code="BA", zone="3", msgType="ADM-CID")
        assert entry["result"]["kind"] == "ACK", entry
        time.sleep(0.3)
        ev = rx.events[0]
        assert ev.event_qualifier == "1"
        assert ev.event_type == "130"
        assert ev.ri == "003"
        assert ev.code == "BA"  # pysiaalarm maps CID back to the SIA code


AES_KEY = "0123456789ABCDEF0123456789ABCDEF"  # 32 chars -> AES-256


def test_encrypted_event_acked_and_parsed(app):
    with Receiver(key=AES_KEY) as rx:
        entry = send(app, rx, code="BA", zone="3", key=AES_KEY)
        assert entry["result"]["kind"] == "ACK", entry
        assert '"*SIA-DCS"' in entry["result"]["sent"]
        time.sleep(0.3)
        ev = rx.events[0]
        assert ev.code == "BA" and ev.ri == "3" and ev.encrypted


def test_encrypted_null_heartbeat_acked(app):
    with Receiver(key=AES_KEY) as rx:
        entry = send(app, rx, code="NULL", key=AES_KEY)
        assert entry["result"]["kind"] == "ACK", entry


def test_encrypted_adm_cid_acked(app):
    with Receiver(key=AES_KEY) as rx:
        entry = send(app, rx, code="FA", zone="12", msgType="ADM-CID", key=AES_KEY)
        assert entry["result"]["kind"] == "ACK", entry
        time.sleep(0.3)
        assert rx.events[0].event_type == "110"


def test_wrong_key_not_acked(app):
    with Receiver(key=AES_KEY) as rx:
        entry = send(app, rx, code="BA", zone="1",
                     key="FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF")
        assert entry["result"]["kind"] != "ACK", entry


def test_demo_sequence_all_acked(app):
    with Receiver() as rx:
        out = api(app, "/api/demo",
                  {"host": "127.0.0.1", "port": rx.port,
                   "transport": "tcp", "account": ACCOUNT})
        assert out["acked"] == out["total"] == 6, out
        time.sleep(0.3)
        codes = sorted(e.code for e in rx.events)
        # NULL heartbeat surfaces as pysiaalarm code RP; 5 events + 1 poll
        assert codes == ["BA", "BR", "FA", "OP", "RP", "YT"]
