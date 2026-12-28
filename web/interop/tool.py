"""Loopback-only LTI 1.3 test receiver. Run with a local TLS certificate and key."""
import secrets
import sys

from flask import Flask, abort, jsonify, request
from flask_caching import Cache
from pylti1p3.contrib.flask import (
    FlaskCacheDataStorage, FlaskMessageLaunch, FlaskOIDCLogin, FlaskRequest,
)
from pylti1p3.tool_config import ToolConfDict

issuer = "https://localhost:10090"
target = "https://127.0.0.1:5397/launch"
config = ToolConfDict({issuer: [{
    "default": True,
    "client_id": "training",
    "auth_login_url": issuer + "/api/lti/authorize",
    "auth_token_url": issuer + "/unused",
    "key_set_url": issuer + "/api/lti/jwks",
    "deployment_ids": ["one"],
}]})

app = Flask(__name__)
app.config.update(SECRET_KEY=secrets.token_hex(), CACHE_TYPE="SimpleCache",
                  SESSION_COOKIE_SAMESITE="None", SESSION_COOKIE_SECURE=True)
cache = Cache(app)


@app.get("/login")
def login():
    if request.args.get("target_link_uri") != target:
        abort(400)
    flow = FlaskOIDCLogin(FlaskRequest(), config, launch_data_storage=FlaskCacheDataStorage(cache))
    return flow.redirect(target)


@app.post("/launch")
def launch():
    flow = FlaskMessageLaunch(FlaskRequest(), config, launch_data_storage=FlaskCacheDataStorage(cache))
    claims = flow.get_launch_data()
    if not flow.is_resource_launch():
        abort(400)
    prefix = "https://purl.imsglobal.org/spec/lti/claim/"
    return jsonify(resource=claims[prefix + "resource_link"], roles=claims[prefix + "roles"],
                   deployment=claims[prefix + "deployment_id"], version=claims[prefix + "version"])


if __name__ == "__main__":
    app.run(host="127.0.0.1", port=5397, ssl_context=(sys.argv[1], sys.argv[2]))
