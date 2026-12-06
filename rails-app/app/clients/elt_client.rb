class EltClient < GovHttpClient
  def self.base_url
    Rails.configuration.x.mock_elt_url
  end
end
