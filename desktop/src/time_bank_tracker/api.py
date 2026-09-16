from __future__ import annotations

import json
import urllib.error
import urllib.request
from dataclasses import dataclass

from .models import TimeBankState


class APIError(RuntimeError):
    def __init__(self, message: str, status: int = 0):
        super().__init__(message)
        self.status = status


@dataclass(frozen=True)
class TokenPair:
    access_token: str
    refresh_token: str
    expires_in: int


class TimeBankAPI:
    def __init__(self, server_url: str):
        self.server_url = server_url.rstrip("/")
        self.access_token = ""

    def _request(self, path: str, method: str = "GET", body: dict | None = None, authenticated: bool = True) -> dict:
        headers = {"Accept": "application/json"}
        data = None
        if body is not None:
            data = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        if authenticated and self.access_token:
            headers["Authorization"] = f"Bearer {self.access_token}"
        request = urllib.request.Request(self.server_url + path, data=data, headers=headers, method=method)
        try:
            with urllib.request.urlopen(request, timeout=10) as response:
                payload = response.read()
                return json.loads(payload) if payload else {}
        except urllib.error.HTTPError as error:
            try:
                message = json.loads(error.read()).get("error", "Request failed")
            except (ValueError, AttributeError):
                message = "Request failed"
            raise APIError(message, error.code) from error
        except urllib.error.URLError as error:
            raise APIError("Cannot reach the Time Bank server") from error

    def exchange_code(self, code: str, verifier: str, redirect_uri: str) -> TokenPair:
        result = self._request("/api/desktop/token", "POST", {
            "grant_type": "authorization_code", "code": code,
            "code_verifier": verifier, "redirect_uri": redirect_uri,
        }, authenticated=False)
        return self._tokens(result)

    def refresh(self, refresh_token: str) -> TokenPair:
        result = self._request("/api/desktop/token", "POST", {
            "grant_type": "refresh_token", "refresh_token": refresh_token,
        }, authenticated=False)
        return self._tokens(result)

    def logout(self, refresh_token: str) -> None:
        self._request("/api/desktop/logout", "POST", {"refresh_token": refresh_token}, authenticated=False)

    def state(self) -> TimeBankState:
        result = self._request("/api/time-bank")
        return TimeBankState.from_json(result["time_bank"])

    def action(self, action: str) -> TimeBankState:
        result = self._request("/api/time-bank", "POST", {"action": action})
        return TimeBankState.from_json(result["time_bank"])

    @staticmethod
    def _tokens(result: dict) -> TokenPair:
        return TokenPair(str(result["access_token"]), str(result["refresh_token"]), int(result["expires_in"]))
