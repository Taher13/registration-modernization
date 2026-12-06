# This file is used by Rack-based servers to start the application.

require_relative "config/coverage" if ENV["COVERAGE"] == "1"
require_relative "config/environment"

run Rails.application
Rails.application.load_server
