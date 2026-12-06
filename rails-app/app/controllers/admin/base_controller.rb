module Admin
  class BaseController < ActionController::Base
    layout "admin"

    http_basic_authenticate_with name: "admin", password: ENV.fetch("ADMIN_PASSWORD", "demo")
  end
end
