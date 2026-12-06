class ApplicationController < ActionController::API
  DEMO_NOTICE = "Demo environment. Synthetic data. Rule values are invented and do not reflect any real DMV.".freeze

  before_action { response.set_header("X-Demo-Notice", DEMO_NOTICE) }
end
