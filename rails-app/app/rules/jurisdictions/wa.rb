require "csv"

module Jurisdictions
  class Wa < Base
    CODE = "WA"

    SCHEDULE_2025_07 = { registration: 3_000, ev: 15_000, hybrid: 7_500 }.freeze
    LEGACY_SCHEDULE = { registration: 2_500, ev: 10_000, hybrid: 0 }.freeze

    WEIGHT_FEE = 5_300
    WEIGHT_LIMIT_KG = 2_700
    TRANSIT_TAX_RATE = BigDecimal("0.011")
    PLATE_FEE = 1_000

    TEMP_TAG_DAYS = 45
    LIEN_DUE_DAYS = 10
    SUBMISSION_DUE_DAYS = 45

    def self.transit_district_zips
      @transit_district_zips ||= CSV.read(Rails.root.join("config/rules/wa_transit_district_zips.csv"), headers: true)
                                    .map { |row| row["zip"] }.to_set
    end

    def fee_schedule
      if Date.current < Date.new(2025, 7, 1)
        LEGACY_SCHEDULE
      else
        SCHEDULE_2025_07
      end
    end

    def fee_lines
      return [] unless resident?

      schedule = fee_schedule
      lines = [["WA_REGISTRATION_FEE", schedule[:registration]]]
      lines << ["WA_PLATE_FEE", PLATE_FEE] unless buyer.has_prior_plate?
      if deal.ev?
        lines << ["WA_EV_FEE", schedule[:ev]]
      elsif deal.plug_in_hybrid? && schedule[:hybrid].positive?
        lines << ["WA_HYBRID_FEE", schedule[:hybrid]]
      end
      lines << ["WA_WEIGHT_FEE", WEIGHT_FEE] if deal.curb_weight_kg.to_i > WEIGHT_LIMIT_KG
      lines << ["WA_REGIONAL_TRANSIT_TAX", transit_tax] if transit_district?
      lines
    end

    def documents_required
      return %w[MCO BILL_OF_SALE HOME_STATE_REGISTRATION_FORMS] unless resident?

      docs = %w[MCO TITLE_APPLICATION BILL_OF_SALE]
      docs << "POWER_OF_ATTORNEY" if deal.business?
      docs << "LEASE_AGREEMENT" if deal.lease?
      docs
    end

    def warning_codes
      codes = []
      codes << "WA_NONRESIDENT_BUYER" unless resident?
      codes << "WA_TRANSIT_DISTRICT" if resident? && transit_district?
      codes
    end

    def delivery_date
      deal.delivered_at.in_time_zone("Pacific Time (US & Canada)").to_date
    end

    def temp_tag_days
      TEMP_TAG_DAYS
    end

    def lien_due_days
      LIEN_DUE_DAYS
    end

    def lien_required?
      resident? && deal.financed?
    end

    def submission_due_days
      SUBMISSION_DUE_DAYS
    end

    def registrant
      return super unless deal.lease?

      {
        "name" => deal.lessor_name,
        "street" => nil,
        "city" => nil,
        "county" => nil,
        "postal_code" => nil,
        "driver_licence_number" => nil
      }
    end

    private

    def transit_district?
      self.class.transit_district_zips.include?(buyer.postal_code.to_s[0, 5])
    end

    def transit_tax
      (BigDecimal(deal.price_cents) * TRANSIT_TAX_RATE).round.to_i
    end
  end
end
