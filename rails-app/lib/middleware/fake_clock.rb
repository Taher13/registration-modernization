require "active_support/testing/time_helpers"

# Runs the request at the instant given in X-Fake-Now (ISO 8601). Never installed in production.
class FakeClock
  include ActiveSupport::Testing::TimeHelpers

  HEADER = "HTTP_X_FAKE_NOW".freeze

  def initialize(app)
    @app = app
  end

  def call(env)
    raw = env[HEADER]
    return @app.call(env) if raw.nil? || raw.strip.empty?

    instant = Time.iso8601(raw)
    travel_to(instant) { @app.call(env) }
  rescue ArgumentError
    [400, { "content-type" => "application/json" }, [{ error: "invalid X-Fake-Now" }.to_json]]
  end
end
