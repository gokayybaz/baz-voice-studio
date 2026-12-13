from __future__ import annotations

from pathlib import Path

import pytest
from pydantic import ValidationError

from app.config import Environment, Settings
from app.main import format_settings_error

TOKEN = "x" * 32
REPO_ROOT = Path(__file__).resolve().parents[2]


def make(**kwargs: object) -> Settings:
    return Settings(_env_file=None, **kwargs)  # type: ignore[arg-type]


def test_defaults_are_local_and_safe() -> None:
    s = make(engine_token=TOKEN)

    assert s.env is Environment.DEVELOPMENT
    assert s.engine_host == "127.0.0.1"
    assert s.engine_port == 8420
    assert s.engine_allow_remote is False
    assert s.log_level == "INFO"


def test_token_is_required_and_hidden() -> None:
    with pytest.raises(ValidationError, match="make setup"):
        make()
    with pytest.raises(ValidationError, match="32"):
        make(engine_token="kisa")

    s = make(engine_token=TOKEN)
    assert TOKEN not in repr(s)
    assert TOKEN not in str(s.model_dump())


def test_non_loopback_host_requires_explicit_opt_in() -> None:
    with pytest.raises(ValidationError, match="BAZ_ENGINE_ALLOW_REMOTE"):
        make(engine_token=TOKEN, engine_host="0.0.0.0")  # noqa: S104

    assert make(engine_token=TOKEN, engine_host="::1").engine_host == "::1"
    assert make(engine_token=TOKEN, engine_host="localhost").engine_host == "localhost"
    remote = make(engine_token=TOKEN, engine_host="0.0.0.0", engine_allow_remote=True)  # noqa: S104
    assert remote.engine_allow_remote


def test_log_level_is_normalized_and_validated() -> None:
    assert make(engine_token=TOKEN, log_level=" debug ").log_level == "DEBUG"
    with pytest.raises(ValidationError):
        make(engine_token=TOKEN, log_level="TRACE")


def test_environment_variables_override_env_file(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    env_file = tmp_path / ".env"
    env_file.write_text(
        f"BAZ_ENGINE_TOKEN={TOKEN}   # yorum\nBAZ_ENGINE_PORT=9000  # yorum\n", encoding="utf-8"
    )
    monkeypatch.setenv("BAZ_ENGINE_PORT", "9100")

    s = Settings(_env_file=env_file)

    assert s.engine_token.get_secret_value() == TOKEN
    assert s.engine_port == 9100


def test_env_example_is_valid_once_token_is_set() -> None:
    """The repository's .env.example must parse; only the token is left for 'make setup'."""
    s = Settings(_env_file=REPO_ROOT / ".env.example", engine_token=TOKEN)

    assert s.engine_port == 8420
    assert s.engine_host == "127.0.0.1"
    assert s.log_level == "INFO"


def test_config_errors_never_echo_secret_values() -> None:
    secret = "cok-gizli-kisa-token"
    with pytest.raises(ValidationError) as excinfo:
        make(engine_token=secret, engine_port=70000)

    message = format_settings_error(excinfo.value)
    assert secret not in message
    assert "BAZ_ENGINE_TOKEN" in message or "engine_port" in message
    assert message.startswith("hata: yapılandırma geçersiz:")
