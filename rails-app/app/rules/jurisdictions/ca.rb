require "csv"

module Jurisdictions
  class Ca < Base
    CODE = "CA"

    REGISTRATION_FEE = 7_300
    BUSINESS_REGISTRATION_FEE = 9_800
    VEHICLE_LICENSE_FEE_RATE = BigDecimal("0.0065")
    EV_ROAD_FEE = 11_800
    PHEV_ROAD_FEE = 5_900
    DEFAULT_COUNTY_FEE = 300
    WEIGHT_FEE_LIGHT = 4_200
    WEIGHT_FEE_HEAVY = 6_400
    WEIGHT_LIGHT_LIMIT_KG = 2_700
    WEIGHT_HEAVY_LIMIT_KG = 3_200
    LATE_PENALTY = 1_500
    TRANSIT_PERMIT_FEE = 1_500
    HIGH_VALUE_THRESHOLD = 15_000_000

    TEMP_TAG_DAYS = 90
    NONRESIDENT_TEMP_TAG_DAYS = 30
    LIEN_DUE_DAYS = 10
    SUBMISSION_DUE_DAYS = 20

    def self.county_fees
      @county_fees ||= CSV.read(Rails.root.join("config/rules/ca_county_fees.csv"), headers: true)
                          .to_h { |row| [row["county"], row["fee_cents"].to_i] }
    end

    def fee_lines
      return [["CA_TRANSIT_PERMIT_FEE", TRANSIT_PERMIT_FEE]] unless resident?

      lines = []
      lines << ["CA_REGISTRATION_FEE", deal.business? ? BUSINESS_REGISTRATION_FEE : REGISTRATION_FEE]
      lines << ["CA_VEHICLE_LICENSE_FEE", vehicle_license_fee]
      road_fee = road_use_fee
      lines << ["CA_ROAD_IMPROVEMENT_FEE", road_fee] if road_fee
      lines << ["CA_COUNTY_FEE", county_fee]
      weight = weight_fee
      lines << ["CA_COMMERCIAL_WEIGHT_FEE", weight] if weight
      lines << ["CA_LATE_PENALTY", LATE_PENALTY] if late?
      lines
    end

    def documents_required
      return %w[MCO BILL_OF_SALE HOME_STATE_TITLE_APPLICATION] unless resident?

      docs = %w[MCO TITLE_APPLICATION BILL_OF_SALE]
      docs << "POWER_OF_ATTORNEY" if deal.business?
      docs << "LEASE_AGREEMENT" if deal.lease?
      docs << "ODOMETER_DISCLOSURE_TRADE_IN" if deal.trade_in_amount.positive?
      docs
    end

    def warning_codes
      codes = []
      codes << "CA_NONRESIDENT_BUYER" unless resident?
      codes << "CA_LIEN_HOME_STATE" if !resident? && deal.financed?
      codes << "CA_COUNTY_DEFAULTED" if resident? && !self.class.county_fees.key?(buyer.county)
      codes << "CA_HIGH_VALUE_REVIEW" if deal.price_cents > HIGH_VALUE_THRESHOLD
      codes << "CA_LATE_SUBMISSION" if resident? && late?
      codes
    end

    def temp_tag_days
      resident? ? TEMP_TAG_DAYS : NONRESIDENT_TEMP_TAG_DAYS
    end

    def lien_required?
      deal.financed? && resident?
    end

    def lien_due_days
      LIEN_DUE_DAYS
    end

    def submission_due_days
      SUBMISSION_DUE_DAYS
    end

    private

    def vehicle_license_fee
      taxable = [deal.price_cents - deal.trade_in_amount, 0].max
      (BigDecimal(taxable) * VEHICLE_LICENSE_FEE_RATE).round(0, :half_up).to_i
    end

    def road_use_fee
      if deal.ev?
        EV_ROAD_FEE
      elsif deal.plug_in_hybrid?
        PHEV_ROAD_FEE
      end
    end

    def county_fee
      self.class.county_fees.fetch(buyer.county, DEFAULT_COUNTY_FEE)
    end

    def weight_fee
      return nil unless deal.business?

      kg = deal.curb_weight_kg.to_i
      if kg > WEIGHT_HEAVY_LIMIT_KG
        WEIGHT_FEE_HEAVY
      elsif kg > WEIGHT_LIGHT_LIMIT_KG
        WEIGHT_FEE_LIGHT
      end
    end

    def late?
      Date.current > submission_due_on
    end
  end
end
