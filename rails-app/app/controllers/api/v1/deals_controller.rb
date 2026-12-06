module Api
  module V1
    class DealsController < BaseController
      def create
        result = DealIntake.call(deal_params, region: current_user.dealer_region)
        if result.success?
          render json: result.deal.as_api_json, status: :created
        else
          render json: { errors: result.errors }, status: :unprocessable_entity
        end
      end

      def show
        render json: find_deal!.as_api_json
      end

      private

      def deal_params
        params.permit(
          :deal_id, :vin, :model, :new_vehicle, :price_cents, :curb_weight_kg, :delivery_at,
          :delivery_jurisdiction, :trade_in_cents,
          lessor: [:name],
          lienholder: %i[name elt_id],
          buyer: [
            :type, :name, :county, :postal_code, :residence_jurisdiction, :has_prior_plate, :driver_licence_number,
            { address: %i[street city postal_code] }
          ]
        ).to_h.with_indifferent_access
      end
    end
  end
end
