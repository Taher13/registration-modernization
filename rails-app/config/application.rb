require_relative "boot"

require "rails"
require "active_model/railtie"
require "active_job/railtie"
require "active_record/railtie"
require "action_controller/railtie"
require "action_view/railtie"

Bundler.require(*Rails.groups)

require_relative "../lib/middleware/fake_clock"

module Registrar
  class Application < Rails::Application
    config.load_defaults 7.1
    config.autoload_lib(ignore: %w(assets tasks middleware))

    config.api_only = true
    config.time_zone = "Pacific Time (US & Canada)"
    config.active_record.default_timezone = :utc

    config.eager_load_paths << Rails.root.join("app/rules")

    unless Rails.env.production?
      config.middleware.insert_before Rack::Runtime, FakeClock
    end

    config.x.mock_dmv_url = ENV.fetch("MOCK_DMV_URL", "http://localhost:4001")
    config.x.mock_elt_url = ENV.fetch("MOCK_ELT_URL", "http://localhost:4002")
    config.x.mock_ppsa_url = ENV.fetch("MOCK_PPSA_URL", "http://localhost:4003")
  end
end
