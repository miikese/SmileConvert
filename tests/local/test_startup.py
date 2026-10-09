import os
from pathlib import Path
import socket
import subprocess
import sys
import pytest
import local_config
import local


def test_environment_is_data_and_preserves_exported_values(monkeypatch,tmp_path):
    monkeypatch.setattr(local_config,'ROOT',tmp_path)
    monkeypatch.setenv('ENGINE_SECRET','already-exported-private-value')
    (tmp_path/'.env').write_text('ENGINE_SECRET=other-value\nQUOTED_TEST_VALUE="literal $(touch forbidden)"\n')
    env=local_config.environment()
    assert env['ENGINE_SECRET']=='already-exported-private-value'
    assert env['QUOTED_TEST_VALUE']=='literal $(touch forbidden)'
    assert not (tmp_path/'forbidden').exists()


def test_stop_refuses_pid_owned_by_another_command(monkeypatch,tmp_path):
    (tmp_path/'.runtime').mkdir();(tmp_path/'.runtime/pid').write_text(str(os.getpid()))
    monkeypatch.setattr(local,'ROOT',tmp_path)
    with pytest.raises(SystemExit,match='does not belong'):local.stop()


def test_occupied_port_preserves_services_and_database(tmp_path):
    root=Path(__file__).resolve().parents[2]
    with socket.socket() as listener:
        listener.bind(('127.0.0.1',0));listener.listen(1)
        port=listener.getsockname()[1]
        env={**os.environ,'ENGINE_SECRET':'test-secret-for-engine-authentication-123456789','ENGINE_URL':'http://127.0.0.1:'+str(port),'LISTEN_ADDR':'127.0.0.1:0','DATABASE_URL':str(tmp_path/'untouched.sqlite')}
        result=subprocess.run([sys.executable,str(root/'scripts/dev.py')],env=env,cwd=root,capture_output=True,text=True,timeout=10)
        assert result.returncode!=0 and 'Existing services were preserved' in result.stderr
        assert not (tmp_path/'untouched.sqlite').exists()
        assert listener.fileno()!=-1
