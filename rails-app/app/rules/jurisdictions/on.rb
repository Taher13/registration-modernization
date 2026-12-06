module Jurisdictions
  class On < Base
    CODE = "ON"

    PERMIT_FEE = 3_200
    PLATE_FEE = 5_900
    BUSINESS_VALIDATION_FEE = 12_000
    TEMP_PERMIT_DAYS = 10
    PPSA_DUE_DAYS = 15
    SUBMISSION_DUE_DAYS = 6

    POSTAL_CODE = /\A[ABCEGHJ-NPRSTVXY]\d[ABCEGHJ-NPRSTV-Z] ?\d[ABCEGHJ-NPRSTV-Z]\d\z/

    def currency
      "CAD"
    end

    def delivery_date
      deal.delivered_at.in_time_zone("Eastern Time (US & Canada)").to_date
    end

    def rejection_codes
      codes = super
      codes << "ON_INVALID_POSTAL_CODE" if resident? && !POSTAL_CODE.match?(buyer.postal_code.to_s)
      codes
    end

    def fee_lines
      return [] unless resident?

      lines = [["ON_VEHICLE_PERMIT_FEE", PERMIT_FEE]]
      lines << ["ON_PLATE_FEE", PLATE_FEE] unless buyer.has_prior_plate?
      lines << ["ON_BUSINESS_VALIDATION_FEE", BUSINESS_VALIDATION_FEE] if deal.business?
      lines
    end

    def documents_required
      return %w[MCO BILL_OF_SALE INTERPROVINCIAL_EXPORT_FORM] unless resident?

      docs = %w[MCO BILL_OF_SALE VEHICLE_PERMIT_APPLICATION]
      docs << "PLATE_PORTABILITY_DECLARATION" if buyer.has_prior_plate?
      docs << "GREEN_PLATE_APPLICATION" if deal.ev?
      docs << "POWER_OF_ATTORNEY" if deal.business?
      docs << "LEASE_AGREEMENT" if deal.lease?
      docs
    end

    def warning_codes
      codes = []
      codes << "ON_OUT_OF_PROVINCE" unless resident?
      codes
    end

    def issue_temp_tag?
      resident? && !buyer.has_prior_plate?
    end

    def temp_tag_days
      TEMP_PERMIT_DAYS
    end

    # Ontario records ownership on the vehicle permit; there is no certificate of title.
    def title_issued?
      false
    end

    def lien_method
      "ppsa"
    end

    def lien_due_days
      PPSA_DUE_DAYS
    end

    def submission_due_days
      SUBMISSION_DUE_DAYS
    end

    def submissions_for(packet)
      super.map do |submission|
        submission[:kind] == "registration_application" ? permit_submission(packet) : submission
      end
    end

    private

    def permit_submission(packet)
      {
        kind: "vehicle_permit_application",
        service: "dmv",
        path: "/vehicle-permits",
        payload: {
          "deal_id" => deal.deal_number,
          "jurisdiction" => code,
          "vin" => deal.vin,
          "model" => deal.model,
          "permit_holder" => registrant,
          "plate" => { "portable" => buyer.has_prior_plate? },
          "fees" => fee_payload(packet),
          "total_cents" => packet.total_cents,
          "currency" => packet.currency
        }
      }
    end
  end
end
