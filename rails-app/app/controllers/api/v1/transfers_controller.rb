module Api
  module V1
    # Changes the owner of record before the registration is submitted, e.g. adding a co-owner
    # that was missed at contract signing.
    class TransfersController < BaseController
      def create
        deal = Deal.find_by!(deal_number: params[:deal_id])
        if deal.registration_prepared?
          return render json: { error: "registration already prepared" }, status: :unprocessable_entity
        end

        co_owner = transfer_params.fetch(:co_owner)
        deal.co_owners.create!(
          full_name: co_owner[:name],
          driver_licence_number: co_owner[:driver_licence_number],
          position: deal.co_owners.count + 1
        )
        render json: deal.reload.as_api_json
      rescue ActionController::ParameterMissing, KeyError => e
        render json: { error: e.message }, status: :unprocessable_entity
      end

      private

      def transfer_params
        params.permit(co_owner: %i[name driver_licence_number]).to_h.with_indifferent_access
      end
    end
  end
end
