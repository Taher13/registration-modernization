module Jurisdictions
  REGISTRY = {
    "CA" => "Jurisdictions::Ca",
    "FL" => "Jurisdictions::Fl",
    "WA" => "Jurisdictions::Wa",
    "ON" => "Jurisdictions::On"
  }.freeze

  class UnsupportedJurisdiction < StandardError; end

  def self.supported_codes
    REGISTRY.keys
  end

  def self.for(code)
    klass = REGISTRY[code.to_s.upcase]
    raise UnsupportedJurisdiction, "no rules for #{code.inspect}" unless klass

    klass.constantize
  end
end
